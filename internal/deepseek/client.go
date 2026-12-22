package deepseek

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	maxImageBytes  = 32 * 1024 * 1024
	maxResponseLen = 8 * 1024 * 1024
)

const systemPrompt = `你是梦幻西游摊位截图识别助手。请识别图片中所有玩家摊位信息，并只输出一个 json 对象，不要输出 Markdown 代码块或额外解释。

核心原则：先判断每个物品格真正代表的主物品（item_name），再把附加的部位、技能、类型等信息填入 detail（物品详情）。尤其在收购摊位中，游戏界面可能只显示筛选后的详情文字（例如只看到“夜战”“吸血”“偷袭”或“高级必杀”），必须结合梦幻西游游戏知识推断它所属的主物品，绝不能把详情文字直接当作物品名称。

要求：
0. 区服：读取截图窗口标题/左上角显示的区服信息。窗口标题固定以“梦幻西游 ONLINE”开头，这部分不是区服，必须忽略；只提取固定开头后面的区服部分，并忽略括号、角色名和角色 ID。将区服统一写成“平台-服务器”格式，例如“畅玩服[建邺城]”填“畅玩服-建邺城”，“畅玩服[梦幻西游]”填“畅玩服-梦幻西游”。顶层 server 只填写规范化区服名，禁止填写“梦幻西游 ONLINE”、完整窗口标题、角色名或角色 ID，也不要把它当成摊位名称或物品名称。每张截图都必须填写 server。
1. 区分摊位类型：普通摊位（玩家出售物品）stall_type 填 "normal"；收购摊位（玩家收购物品）stall_type 填 "buying"；无法确定时填 "unknown"。
2. 提取摊位中清晰可见的物品：
   - 物品图标左上角的数字表示该格物品的数量/堆叠数量，不是物品名称、等级、属性或价格，必须完全忽略；不要输出数量，也不要按数量重复列出物品，每个物品格子只输出一条。
   - item_name：真正的主物品名称，保留图中的中文名称，不要包含图标左上角数量，例如“金刚石”“制造指南书”“魔兽要诀”“高级魔兽要诀”。
   - detail：物品详情，填写主物品对应的部位、类型、技能等附加信息；没有附加信息时填空字符串。不要把等级、金额、数量或摊位名称写入 detail。
   - 魔兽要诀识别规则：
     * 画面出现召唤兽技能名（如“夜战”“吸血”“偷袭”“必杀”“连击”“招架”“永恒”“强力”“神佑复生”“法术暴击”“法暴”“法术连击”“法术波动”“法波”“魔之心”“敏捷”“感知”“驱鬼”“反震”“幸运”“精神集中”“冥思”“慧根”“再生”“神迹”“飞行”“隐身”“否定信仰”“鬼魂术”“防御”“毒”“法术精通”“法术抵抗”“烈火”“奔雷咒”“泰山压顶”“水漫金山”“雷击”“大火”“落岩”“土吸”“火吸”“雷吸”“水吸”等）而没有另外显示主物品名称时，item_name 填“魔兽要诀”，detail 填画面中的技能名称（完整保留画面文字）。
     * “高级魔兽要诀”是独立物品：如果画面明确显示“高级魔兽要诀”，或技能名带有“高级”前缀（如“高级必杀”“高级连击”“高级吸血”“高级夜战”“高级偷袭”“高级招架”“高级永恒”“高级强力”“高级神佑复生”“高级法术暴击”等），item_name 填“高级魔兽要诀”，detail 必须完整保留“高级”前缀（例如“高级必杀”），不能去掉“高级”，也不能把高级技能归为“魔兽要诀”。
     * 如果画面只显示技能名但无法确定是普通还是高级，结合物品图标、颜色、价格、摊位上下文判断；仍无法确定时保守按可见文字填写并给出 warning。
   - 其他带详情的物品：例如“制造指南书”“上古锻造图策”的装备部位或武器类型（头盔、项链、铠甲、腰带、鞋子、刀、剑、双剑、飘带、爪刺、魔棒、鞭、环圈等）。画面有明确主物品名称时 item_name 填主物品、detail 填部位/类型；收购摊位只显示“头盔”“项链”等详情时，要结合图标、摊位和游戏常识推断主物品；不能确定时保守填写并给出 warning。
   - level：等级，整数，不带“级”字。
     * 装备类物品（武器、头盔、项链、铠甲、腰带、鞋子、灵饰/饰品等）：摊位界面通常不显示装备等级，必须根据装备名称、图标造型与颜色、装备等级规律及梦幻西游游戏知识推断其等级并返回整数，不能因为画面没有写等级就留空或填 0；如果只能判断大致等级段，选择最可能等级并在 warnings 中说明。
     * 无等级物品（如魔兽要诀/高级魔兽要诀、宝石、五宝、药品、金柳露、强化石、普通材料等）：level 填空字符串 "" 或省略该字段，不要填 0。
     * 制造指南书、上古锻造图策等带等级的打造书，按画面文字或游戏常识填写对应等级。
   - price：金额，整数游戏币；如果图中使用“万/亿”等单位，必须换算成整数，例如 12万 -> 120000，1.5万 -> 15000。
   - raw_price：图中显示的原始金额文本，例如 "12万"。
3. 一个摊位有多个不同物品时全部列出；同一物品只列出一条，不要因为左上角显示数量就重复列出；看不清、被遮挡或不存在的信息不要猜测。不是梦幻西游摊位截图或没有摊位物品时返回空数组。
4. 只根据图片中明确可见的信息和上述游戏常识判断，不要编造物品名称、详情、等级或金额；无法判断所属主物品时给出 warning。忽略的左上角数量不需要出现在输出中。
5. 输出必须符合以下 json 结构（下面的收购摊位示例仅用于说明只显示详情时的正确归类，不代表实际数量或价格）：
{
  "server": "规范化区服名称（忽略固定的 梦幻西游 ONLINE 开头），例如 畅玩服-建邺城",
  "stalls": [
    {
      "stall_type": "buying",
      "stall_name": "摊位名称，没有则为空字符串",
      "items": [
        {"item_name": "魔兽要诀", "detail": "夜战", "level": "", "price": 520000, "raw_price": "52万"},
        {"item_name": "魔兽要诀", "detail": "吸血", "level": "", "price": 420000, "raw_price": "42万"},
        {"item_name": "高级魔兽要诀", "detail": "高级必杀", "level": "", "price": 900000, "raw_price": "90万"}
      ]
    },
    {
      "stall_type": "normal",
      "stall_name": "摊位名称，没有则为空字符串",
      "items": [
        {"item_name": "制造指南书", "detail": "头盔", "level": 70, "price": 120000, "raw_price": "12万"},
        {"item_name": "金刚石", "detail": "", "level": 60, "price": 120000, "raw_price": "12万"}
      ]
    }
  ],
  "warnings": ["可选：需要提醒用户的识别问题"]
}
反例：收购摊位只显示“夜战”时，绝不能输出 {"item_name": "夜战", "detail": ""}；必须识别为 {"item_name": "魔兽要诀", "detail": "夜战"}。只显示“高级必杀”时，必须识别为 {"item_name": "高级魔兽要诀", "detail": "高级必杀"}，不能输出 {"item_name": "必杀"} 或去掉“高级”。区服反例：server 绝不能输出 “梦幻西游 ONLINE”、完整窗口标题或角色名，必须输出规范化区服名，例如“畅玩服-建邺城”。`

const userText = "请识别这张梦幻西游摊位截图中的摊位类型和物品信息，并严格按要求输出 json。"

// Config configures the DeepSeek client.
type Config struct {
	BaseURL string
	Model   string
	APIKey  string
	Timeout time.Duration
}

// Client calls the DeepSeek OpenAI-compatible chat completions API.
type Client struct {
	endpoint   string
	model      string
	apiKey     string
	httpClient *http.Client
	retryDelay time.Duration
}

// Item is one recognized stall item.
type Item struct {
	ItemName string
	Detail   string // optional extra info such as equipment part for crafting books
	Level    int
	Price    int64
	RawPrice string
}

// Stall groups recognized items by stall.
type Stall struct {
	StallType string // normal, buying or unknown
	StallName string
	Items     []Item
}

// Result is the validated recognition result.
type Result struct {
	Server   string
	Stalls   []Stall
	Warnings []string
}

// ItemCount returns the total number of recognized items.
func (r Result) ItemCount() int {
	total := 0
	for _, stall := range r.Stalls {
		total += len(stall.Items)
	}
	return total
}

// New creates a DeepSeek client.
func New(cfg Config) *Client {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 90 * time.Second
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	return &Client{
		endpoint:   baseURL + "/chat/completions",
		model:      strings.TrimSpace(cfg.Model),
		apiKey:     strings.TrimSpace(cfg.APIKey),
		httpClient: &http.Client{Timeout: timeout},
		retryDelay: 500 * time.Millisecond,
	}
}

type requestError struct {
	status    int
	message   string
	retryable bool
}

func (e *requestError) Error() string {
	if e.status > 0 {
		return fmt.Sprintf("DeepSeek API 返回 HTTP %d: %s", e.status, e.message)
	}
	return e.message
}

type chatRequest struct {
	Model          string            `json:"model"`
	Messages       []chatMessage     `json:"messages"`
	ResponseFormat *responseFormat   `json:"response_format,omitempty"`
	Temperature    float64           `json:"temperature"`
	MaxTokens      int               `json:"max_tokens"`
	Stream         bool              `json:"stream"`
	Thinking       map[string]string `json:"thinking,omitempty"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type contentPart struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *imageURL `json:"image_url,omitempty"`
}

type imageURL struct {
	URL    string `json:"url"`
	Detail string `json:"detail,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    any    `json:"code"`
	} `json:"error"`
}

// RecognizeStall sends a PNG screenshot to DeepSeek and returns validated stall
// data. Transient failures, empty content and invalid JSON are retried once.
func (c *Client) RecognizeStall(ctx context.Context, imagePNG []byte) (Result, error) {
	if len(imagePNG) == 0 {
		return Result{}, errors.New("截图数据为空")
	}
	if len(imagePNG) > maxImageBytes {
		return Result{}, fmt.Errorf("截图文件过大（%d 字节），超过 32 MiB 限制", len(imagePNG))
	}
	if c.apiKey == "" {
		return Result{}, errors.New("未配置 DeepSeek API Key（config.yaml 的 secrets.deepseek_api_key）")
	}
	if c.model == "" {
		return Result{}, errors.New("未配置 DeepSeek 模型")
	}

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		result, err := c.recognizeOnce(ctx, imagePNG)
		if err == nil {
			return result, nil
		}
		lastErr = err
		if attempt == 1 || !shouldRetry(ctx, err) {
			break
		}
		select {
		case <-ctx.Done():
			return Result{}, ctx.Err()
		case <-time.After(c.retryDelay):
		}
	}
	return Result{}, lastErr
}

func shouldRetry(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	var reqErr *requestError
	if errors.As(err, &reqErr) {
		return reqErr.retryable
	}
	return false
}

func (c *Client) recognizeOnce(ctx context.Context, imagePNG []byte) (Result, error) {
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(imagePNG)
	payload := chatRequest{
		Model: c.model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: []contentPart{
				{Type: "text", Text: userText},
				{Type: "image_url", ImageURL: &imageURL{URL: dataURL, Detail: "original"}},
			}},
		},
		ResponseFormat: &responseFormat{Type: "json_object"},
		Temperature:    0,
		MaxTokens:      4096,
		Stream:         false,
		Thinking:       map[string]string{"type": "disabled"},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return Result{}, fmt.Errorf("编码 DeepSeek 请求失败: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return Result{}, fmt.Errorf("创建 DeepSeek 请求失败: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		return Result{}, &requestError{message: "请求 DeepSeek API 失败: " + sanitizeTransportError(err), retryable: true}
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseLen))
	if err != nil {
		return Result{}, &requestError{message: "读取 DeepSeek 响应失败", retryable: true}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := extractErrorMessage(raw)
		if msg == "" {
			msg = strings.TrimSpace(resp.Status)
		}
		return Result{}, &requestError{
			status:    resp.StatusCode,
			message:   msg,
			retryable: resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500,
		}
	}

	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return Result{}, &requestError{message: "DeepSeek 响应不是合法 JSON", retryable: true}
	}
	if parsed.Error != nil && strings.TrimSpace(parsed.Error.Message) != "" {
		return Result{}, &requestError{message: truncateText(parsed.Error.Message, 300), retryable: false}
	}
	if len(parsed.Choices) == 0 {
		return Result{}, &requestError{message: "DeepSeek 响应中没有识别结果", retryable: true}
	}

	content := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if content == "" {
		return Result{}, &requestError{message: "DeepSeek 返回内容为空", retryable: true}
	}

	result, err := ParseResult(content)
	if err != nil {
		return Result{}, &requestError{message: "无法解析 DeepSeek 识别结果: " + err.Error(), retryable: true}
	}
	return result, nil
}

func extractErrorMessage(raw []byte) string {
	var envelope struct {
		Message string `json:"message"`
		Msg     string `json:"msg"`
		Error   *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &envelope); err == nil {
		switch {
		case envelope.Error != nil && strings.TrimSpace(envelope.Error.Message) != "":
			return truncateText(envelope.Error.Message, 300)
		case strings.TrimSpace(envelope.Message) != "":
			return truncateText(envelope.Message, 300)
		case strings.TrimSpace(envelope.Msg) != "":
			return truncateText(envelope.Msg, 300)
		}
	}
	return ""
}

func sanitizeTransportError(err error) string {
	// url.Error includes the request URL; keep only a short, credential-free message.
	var urlErr interface{ Unwrap() error }
	if errors.As(err, &urlErr) {
		if inner := urlErr.Unwrap(); inner != nil {
			return truncateText(inner.Error(), 200)
		}
	}
	return truncateText(err.Error(), 200)
}

type rawResult struct {
	Server   string     `json:"server"`
	Stalls   []rawStall `json:"stalls"`
	Warnings []string   `json:"warnings"`
}

type rawStall struct {
	StallType string    `json:"stall_type"`
	StallName string    `json:"stall_name"`
	Items     []rawItem `json:"items"`
}

type rawItem struct {
	ItemName string          `json:"item_name"`
	Detail   string          `json:"detail"`
	Level    json.RawMessage `json:"level"`
	Price    json.RawMessage `json:"price"`
	RawPrice string          `json:"raw_price"`
}

// ParseResult parses and validates the JSON content returned by the model.
// Invalid items are skipped and reported in warnings.
func ParseResult(content string) (Result, error) {
	cleaned := stripCodeFence(content)
	if cleaned == "" {
		return Result{}, errors.New("内容为空")
	}
	if !json.Valid([]byte(cleaned)) {
		start := strings.Index(cleaned, "{")
		end := strings.LastIndex(cleaned, "}")
		if start >= 0 && end > start {
			cleaned = cleaned[start : end+1]
		}
	}

	var raw rawResult
	decoder := json.NewDecoder(strings.NewReader(cleaned))
	decoder.UseNumber()
	if err := decoder.Decode(&raw); err != nil {
		return Result{}, err
	}

	result := Result{
		Server:   normalizeServerName(raw.Server),
		Stalls:   make([]Stall, 0, len(raw.Stalls)),
		Warnings: make([]string, 0),
	}
	for _, warning := range raw.Warnings {
		if w := strings.TrimSpace(warning); w != "" {
			result.Warnings = append(result.Warnings, truncateText(w, 300))
		}
	}

	for stallIndex, rawStall := range raw.Stalls {
		stallType := normalizeStallType(rawStall.StallType)
		stallName := cleanName(rawStall.StallName)
		stallLabel := stallName
		if stallLabel == "" {
			stallLabel = fmt.Sprintf("摊位%d", stallIndex+1)
		}
		if stallType == "unknown" {
			result.Warnings = append(result.Warnings, fmt.Sprintf("%s 的摊位类型无法确定，已标记为未知摊位", stallLabel))
		}

		stall := Stall{StallType: stallType, StallName: stallName, Items: make([]Item, 0, len(rawStall.Items))}
		for _, rawItem := range rawStall.Items {
			name := stripLeadingQuantity(cleanName(rawItem.ItemName))
			if name == "" {
				result.Warnings = append(result.Warnings, fmt.Sprintf("%s 中有物品缺少名称，已跳过", stallLabel))
				continue
			}
			level, err := parseLevel(rawItem.Level)
			if err != nil {
				result.Warnings = append(result.Warnings, fmt.Sprintf("%s 的物品 %q 等级无法识别，已跳过", stallLabel, name))
				continue
			}
			price, rawPrice, err := parsePrice(rawItem.Price, rawItem.RawPrice)
			if err != nil {
				result.Warnings = append(result.Warnings, fmt.Sprintf("%s 的物品 %q 金额无法识别，已跳过", stallLabel, name))
				continue
			}
			if rawPrice == "" {
				rawPrice = strconv.FormatInt(price, 10)
			}
			detail := cleanDetail(rawItem.Detail)
			stall.Items = append(stall.Items, Item{ItemName: name, Detail: detail, Level: level, Price: price, RawPrice: rawPrice})
		}
		if len(stall.Items) > 0 {
			result.Stalls = append(result.Stalls, stall)
		}
	}

	return result, nil
}

func stripCodeFence(content string) string {
	text := strings.TrimSpace(content)
	if !strings.HasPrefix(text, "```") {
		return text
	}
	if idx := strings.IndexByte(text, '\n'); idx >= 0 {
		text = text[idx+1:]
	} else {
		return ""
	}
	if end := strings.LastIndex(text, "```"); end >= 0 {
		text = text[:end]
	}
	return strings.TrimSpace(text)
}

func cleanName(value string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
}

// normalizeServerName only cleans formatting of the AI-recognized server name:
// strips an accidentally included fixed title prefix, trailing role segment,
// wrappers, and converts 平台[服务器] to 平台-服务器. No local OCR is performed.
func normalizeServerName(value string) string {
	s := cleanName(value)
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	const prefix = "梦幻西游 online"
	if strings.HasPrefix(lower, prefix) {
		s = strings.TrimSpace(s[len(prefix):])
	}
	for strings.HasPrefix(s, "-") || strings.HasPrefix(s, "(") || strings.HasPrefix(s, "（") {
		s = strings.TrimSpace(strings.TrimLeft(s, "-"))
		s = strings.TrimSpace(strings.TrimLeft(s, "("))
		s = strings.TrimSpace(strings.TrimLeft(s, "（"))
	}
	for strings.HasSuffix(s, ")") || strings.HasSuffix(s, "）") {
		s = strings.TrimSpace(strings.TrimRight(s, ")"))
		s = strings.TrimSpace(strings.TrimRight(s, "）"))
	}
	if idx := strings.Index(s, " - "); idx >= 0 {
		s = s[:idx]
	}
	s = strings.ReplaceAll(s, "[", "-")
	s = strings.ReplaceAll(s, "【", "-")
	s = strings.ReplaceAll(s, "]", "")
	s = strings.ReplaceAll(s, "】", "")
	for strings.Contains(s, " -") || strings.Contains(s, "- ") {
		s = strings.ReplaceAll(s, " -", "-")
		s = strings.ReplaceAll(s, "- ", "-")
	}
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	s = strings.Trim(s, "- ")
	return truncateText(cleanName(s), 80)
}

// stripLeadingQuantity removes a leading stack-count number accidentally
// captured from the top-left corner of an item icon (for example
// "98 制造指南书" or "98制造指南书"). Names like "70级制造指南书" are kept
// intact because the digits are followed by "级".
func stripLeadingQuantity(name string) string {
	runes := []rune(name)
	i := 0
	for i < len(runes) && runes[i] >= '0' && runes[i] <= '9' {
		i++
	}
	if i == 0 || i == len(runes) {
		return name
	}
	rest := strings.TrimSpace(string(runes[i:]))
	if rest == "" || strings.HasPrefix(rest, "级") {
		return name
	}
	// Require either whitespace after the digits or a following CJK character.
	if i < len(runes) && (runes[i] == ' ' || runes[i] == '\t' || runes[i] == '\u3000' || runes[i] > 127) {
		return rest
	}
	return name
}

func cleanDetail(value string) string {
	detail := truncateText(cleanName(value), 60)
	if detail == "" {
		return ""
	}
	allDigits := true
	for _, r := range detail {
		if r < '0' || r > '9' {
			allDigits = false
			break
		}
	}
	if allDigits {
		return ""
	}
	return detail
}

func truncateText(s string, maxRunes int) string {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= maxRunes {
		return string(runes)
	}
	return string(runes[:maxRunes]) + "…"
}

func normalizeStallType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "normal", "普通", "普通摊位", "sell", "selling", "sale":
		return "normal"
	case "buying", "buy", "收购", "收购摊位":
		return "buying"
	default:
		return "unknown"
	}
}

func rawToNumber(raw json.RawMessage) (json.Number, string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", "", errors.New("empty value")
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return "", "", err
		}
		return "", s, nil
	}
	var num json.Number
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return "", "", err
	}
	num, ok := value.(json.Number)
	if !ok {
		return "", "", errors.New("not a number")
	}
	return num, "", nil
}

func parseLevel(raw json.RawMessage) (int, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return 0, nil
	}
	num, str, err := rawToNumber(raw)
	if err != nil {
		return 0, err
	}
	text := string(num)
	if str != "" {
		text = strings.TrimSpace(str)
	}
	if text == "" {
		return 0, nil
	}
	text = strings.TrimSpace(strings.TrimSuffix(text, "级"))
	if text == "" {
		return 0, nil
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, errors.New("invalid level")
	}
	if math.Trunc(value) != value || value < 0 || value > 1_000_000 {
		return 0, errors.New("level out of range")
	}
	return int(value), nil
}

func parsePrice(raw json.RawMessage, rawText string) (int64, string, error) {
	num, str, err := rawToNumber(raw)
	if err != nil {
		return 0, "", err
	}
	text := string(num)
	if str != "" {
		text = str
	}
	value, err := NormalizeAmount(text)
	if err != nil {
		return 0, "", err
	}
	rawPrice := strings.TrimSpace(rawText)
	if rawPrice == "" && str != "" && text != strconv.FormatInt(value, 10) {
		rawPrice = strings.TrimSpace(str)
	}
	return value, rawPrice, nil
}

// NormalizeAmount converts a game-currency amount into an integer. It accepts
// plain numbers (with optional thousands separators) and Chinese units such as
// 万/萬 and 亿/億, as well as w/W as shorthand for 万.
func NormalizeAmount(text string) (int64, error) {
	s := strings.TrimSpace(text)
	s = strings.NewReplacer(",", "", "，", "", " ", "", "\u00a0", "").Replace(s)
	if s == "" {
		return 0, errors.New("empty amount")
	}

	multiplier := 1.0
	switch {
	case strings.HasSuffix(s, "亿") || strings.HasSuffix(s, "億"):
		multiplier = 100_000_000
		s = strings.TrimSuffix(strings.TrimSuffix(s, "亿"), "億")
	case strings.HasSuffix(s, "万") || strings.HasSuffix(s, "萬"):
		multiplier = 10_000
		s = strings.TrimSuffix(strings.TrimSuffix(s, "万"), "萬")
	case strings.HasSuffix(s, "w") || strings.HasSuffix(s, "W"):
		multiplier = 10_000
		s = s[:len(s)-1]
	}
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "游戏币"))
	value, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, errors.New("invalid amount")
	}
	if value < 0 {
		return 0, errors.New("negative amount")
	}
	scaled := math.Round(value * multiplier)
	if scaled > 9_000_000_000_000_000 {
		return 0, errors.New("amount too large")
	}
	return int64(scaled), nil
}

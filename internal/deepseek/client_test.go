package deepseek

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRecognizeStallRequestAndParsing(t *testing.T) {
	var attempts atomic.Int32
	var authHeader string
	var requestBody map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		if r.URL.Path != "/chat/completions" {
			t.Errorf("request path = %q, want /chat/completions", r.URL.Path)
		}
		authHeader = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &requestBody); err != nil {
			t.Errorf("request body is not JSON: %v", err)
		}
		if strings.Contains(string(raw), "test-image-bytes") {
			t.Error("request body unexpectedly contains raw image bytes")
		}

		content := `{
			"server": " 畅玩服-梦幻西游 ",
			"stalls": [
				{
					"stall_type": "normal",
					"stall_name": "低价杂货",
					"items": [
						{"item_name": "金刚石", "level": 60, "price": 120000, "raw_price": "12万"},
						{"item_name": "定魂珠", "level": "70级", "price": "9.5万"}
					]
				},
				{
					"stall_type": "收购",
					"stall_name": "",
					"items": [
						{"item_name": "夜光珠", "level": 80, "price": 80000, "raw_price": "80000"}
					]
				}
			],
			"warnings": ["截图左侧有遮挡"]
		}`
		response := map[string]any{
			"choices": []map[string]any{
				{
					"finish_reason": "stop",
					"message":       map[string]any{"content": content},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()

	client := New(Config{
		BaseURL: server.URL,
		Model:   "deepseek-flash",
		APIKey:  "test-key",
		Timeout: 5 * time.Second,
	})

	result, err := client.RecognizeStall(context.Background(), []byte("test-image-bytes"))
	if err != nil {
		t.Fatalf("RecognizeStall() error = %v", err)
	}
	if attempts.Load() != 1 {
		t.Errorf("attempts = %d, want 1", attempts.Load())
	}
	if authHeader != "Bearer test-key" {
		t.Errorf("Authorization = %q, want Bearer test-key", authHeader)
	}
	if requestBody["model"] != "deepseek-flash" {
		t.Errorf("model = %v, want deepseek-flash", requestBody["model"])
	}
	if rf, ok := requestBody["response_format"].(map[string]any); !ok || rf["type"] != "json_object" {
		t.Errorf("response_format = %#v, want json_object", requestBody["response_format"])
	}
	if thinking, ok := requestBody["thinking"].(map[string]any); !ok || thinking["type"] != "disabled" {
		t.Errorf("thinking = %#v, want disabled", requestBody["thinking"])
	}
	messages, ok := requestBody["messages"].([]any)
	if !ok || len(messages) != 2 {
		t.Fatalf("messages = %#v, want two messages", requestBody["messages"])
	}
	systemMessage := messages[0].(map[string]any)
	systemPromptText := systemMessage["content"].(string)
	if !strings.Contains(systemPromptText, "detail") {
		t.Error("system prompt does not mention detail field")
	}
	if !strings.Contains(systemPromptText, "左上角") || !strings.Contains(systemPromptText, "数量") {
		t.Error("system prompt does not instruct ignoring top-left quantity number")
	}
	if !strings.Contains(systemPromptText, "不要填 0") {
		t.Error("system prompt does not instruct leaving zero level empty")
	}
	for _, want := range []string{"魔兽要诀", "高级魔兽要诀", "高级必杀", "收购摊位", "夜战"} {
		if !strings.Contains(systemPromptText, want) {
			t.Errorf("system prompt missing item-category guidance %q", want)
		}
	}
	for _, want := range []string{"装备类物品", "摊位界面通常不显示装备等级", "推断其等级", "不能因为画面没有写等级就留空或填 0"} {
		if !strings.Contains(systemPromptText, want) {
			t.Errorf("system prompt missing equipment level guidance %q", want)
		}
	}
	for _, want := range []string{"顶层 server 只填写规范化区服名", "梦幻西游 ONLINE", "不是区服", "畅玩服-建邺城", "畅玩服[建邺城]"} {
		if !strings.Contains(systemPromptText, want) {
			t.Errorf("system prompt missing server guidance %q", want)
		}
	}
	userMessage := messages[1].(map[string]any)
	parts := userMessage["content"].([]any)
	imagePart := parts[1].(map[string]any)
	imageURL := imagePart["image_url"].(map[string]any)
	if !strings.HasPrefix(imageURL["url"].(string), "data:image/png;base64,") {
		t.Errorf("image url does not use PNG data URL")
	}
	if imageURL["detail"] != "original" {
		t.Errorf("image detail = %v, want original", imageURL["detail"])
	}

	if result.Server != "畅玩服-梦幻西游" {
		t.Errorf("Server = %q, want 畅玩服-梦幻西游", result.Server)
	}
	if len(result.Stalls) != 2 {
		t.Fatalf("len(Stalls) = %d, want 2", len(result.Stalls))
	}
	if result.Stalls[0].StallType != "normal" || result.Stalls[0].StallName != "低价杂货" {
		t.Errorf("stall 0 = %+v", result.Stalls[0])
	}
	if len(result.Stalls[0].Items) != 2 {
		t.Fatalf("stall 0 items = %d, want 2", len(result.Stalls[0].Items))
	}
	first := result.Stalls[0].Items[0]
	if first.ItemName != "金刚石" || first.Level != 60 || first.Price != 120000 || first.RawPrice != "12万" {
		t.Errorf("first item = %+v", first)
	}
	second := result.Stalls[0].Items[1]
	if second.Level != 70 || second.Price != 95000 || second.RawPrice != "9.5万" {
		t.Errorf("second item = %+v", second)
	}
	if result.Stalls[1].StallType != "buying" || result.Stalls[1].StallName != "" {
		t.Errorf("stall 1 = %+v", result.Stalls[1])
	}
	if result.ItemCount() != 3 {
		t.Errorf("ItemCount() = %d, want 3", result.ItemCount())
	}
	if len(result.Warnings) != 1 || result.Warnings[0] != "截图左侧有遮挡" {
		t.Errorf("Warnings = %#v", result.Warnings)
	}
}

func TestRecognizeStallRetriesTransientFailure(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			http.Error(w, `{"error":{"message":"temporary failure"}}`, http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"stalls\":[],\"warnings\":[]}"}}]}`))
	}))
	defer server.Close()

	client := New(Config{BaseURL: server.URL, Model: "deepseek-flash", APIKey: "test-key", Timeout: 5 * time.Second})
	client.retryDelay = time.Millisecond

	result, err := client.RecognizeStall(context.Background(), []byte("png"))
	if err != nil {
		t.Fatalf("RecognizeStall() error = %v", err)
	}
	if attempts.Load() != 2 {
		t.Errorf("attempts = %d, want 2", attempts.Load())
	}
	if result.ItemCount() != 0 {
		t.Errorf("ItemCount() = %d, want 0", result.ItemCount())
	}
}

func TestRecognizeStallDoesNotRetryAuthFailure(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		http.Error(w, `{"error":{"message":"invalid api key"}}`, http.StatusUnauthorized)
	}))
	defer server.Close()

	client := New(Config{BaseURL: server.URL, Model: "deepseek-flash", APIKey: "test-key", Timeout: 5 * time.Second})
	client.retryDelay = time.Millisecond
	_, err := client.RecognizeStall(context.Background(), []byte("png"))
	if err == nil {
		t.Fatal("RecognizeStall() error = nil, want auth error")
	}
	if attempts.Load() != 1 {
		t.Errorf("attempts = %d, want 1", attempts.Load())
	}
	if strings.Contains(err.Error(), "test-key") {
		t.Error("error message leaked API key")
	}
}

func TestRecognizeStallRetriesEmptyContentThenFails(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"content":"   "}}]}`))
	}))
	defer server.Close()

	client := New(Config{BaseURL: server.URL, Model: "deepseek-flash", APIKey: "test-key", Timeout: 5 * time.Second})
	client.retryDelay = time.Millisecond
	if _, err := client.RecognizeStall(context.Background(), []byte("png")); err == nil {
		t.Fatal("RecognizeStall() error = nil, want empty content error")
	}
	if attempts.Load() != 2 {
		t.Errorf("attempts = %d, want 2", attempts.Load())
	}
}

func TestRecognizeStallRequiresAPIKey(t *testing.T) {
	client := New(Config{BaseURL: "http://127.0.0.1:1", Model: "deepseek-flash"})
	if _, err := client.RecognizeStall(context.Background(), []byte("png")); err == nil {
		t.Fatal("RecognizeStall() error = nil, want API key error")
	}
}

func TestParseResultSkipsInvalidItemsAndNormalizesTypes(t *testing.T) {
	content := "```json\n" + `{
		"stalls": [
			{
				"stall_type": "普通摊位",
				"items": [
					{"item_name": "", "level": 60, "price": 100},
					{"item_name": "金刚石", "level": "abc", "price": 100},
					{"item_name": "定魂珠", "level": 60, "price": "不祥"},
					{"item_name": "夜光珠", "detail": " 头盔 ", "level": 60, "price": "12.5w"}
				]
			},
			{
				"stall_type": "something-else",
				"items": [{"item_name": "龙鳞", "level": 60, "price": 5000}]
			}
		]
	}` + "\n```"

	result, err := ParseResult(content)
	if err != nil {
		t.Fatalf("ParseResult() error = %v", err)
	}
	if len(result.Stalls) != 2 {
		t.Fatalf("len(Stalls) = %d, want 2", len(result.Stalls))
	}
	if len(result.Stalls[0].Items) != 1 || result.Stalls[0].Items[0].ItemName != "夜光珠" || result.Stalls[0].Items[0].Detail != "头盔" || result.Stalls[0].Items[0].Price != 125000 {
		t.Errorf("stall 0 items = %+v, want only 夜光珠/头盔 at 125000", result.Stalls[0].Items)
	}
	if result.Stalls[1].StallType != "unknown" {
		t.Errorf("stall 1 type = %q, want unknown", result.Stalls[1].StallType)
	}
	if got := result.Stalls[1].Items[0].Detail; got != "" {
		t.Errorf("missing detail = %q, want empty", got)
	}
	if len(result.Warnings) < 4 {
		t.Errorf("Warnings = %#v, want invalid item and unknown type warnings", result.Warnings)
	}
}

func TestNormalizeServerName(t *testing.T) {
	tests := map[string]string{
		"畅玩服[建邺城]": "畅玩服-建邺城",
		"梦幻西游 ONLINE - (畅玩服[建邺城] - 角色名[123456])": "畅玩服-建邺城",
		"梦幻西游 ONLINE":            "",
		" 畅玩服-梦幻西游 ":             "畅玩服-梦幻西游",
		"畅玩服【梦幻西游】":              "畅玩服-梦幻西游",
		"梦幻西游 ONLINE - 畅玩服[建邺城]": "畅玩服-建邺城",
	}
	for input, want := range tests {
		if got := normalizeServerName(input); got != want {
			t.Errorf("normalizeServerName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestParseResultIgnoresQuantity(t *testing.T) {
	content := `{
		"stalls": [
			{
				"stall_type": "normal",
				"items": [
					{"item_name": "98 制造指南书", "detail": "98", "quantity": 98, "level": 95, "price": 120000, "raw_price": "12万"},
					{"item_name": "98金刚石", "detail": "", "level": 60, "price": 5000},
					{"item_name": "70级制造指南书", "detail": "头盔", "level": 70, "price": 1000}
				]
			}
		],
		"warnings": []
	}`
	result, err := ParseResult(content)
	if err != nil {
		t.Fatalf("ParseResult() error = %v", err)
	}
	if len(result.Stalls) != 1 || len(result.Stalls[0].Items) != 3 {
		t.Fatalf("result = %+v, want 3 items", result)
	}
	items := result.Stalls[0].Items
	if items[0].ItemName != "制造指南书" || items[0].Detail != "" || items[0].Level != 95 {
		t.Errorf("quantity-prefixed item = %+v, want 制造指南书 with empty detail", items[0])
	}
	if items[1].ItemName != "金刚石" || items[1].Detail != "" {
		t.Errorf("quantity-prefixed item = %+v, want 金刚石", items[1])
	}
	if items[2].ItemName != "70级制造指南书" || items[2].Detail != "头盔" {
		t.Errorf("level-prefixed item = %+v, must not lose 70级", items[2])
	}
}

func TestParseResultZeroOrMissingLevelIsEmpty(t *testing.T) {
	content := `{
		"stalls": [
			{
				"stall_type": "normal",
				"items": [
					{"item_name": "金柳露", "level": 0, "price": 1000},
					{"item_name": "月华露", "level": "0级", "price": 2000},
					{"item_name": "超级金柳露", "level": "", "price": 3000},
					{"item_name": "高级金柳露", "price": 4000}
				]
			}
		],
		"warnings": []
	}`
	result, err := ParseResult(content)
	if err != nil {
		t.Fatalf("ParseResult() error = %v", err)
	}
	if len(result.Stalls) != 1 || len(result.Stalls[0].Items) != 4 {
		t.Fatalf("result = %+v, want 4 items", result)
	}
	for i, item := range result.Stalls[0].Items {
		if item.Level != 0 {
			t.Errorf("items[%d] level = %d, want 0 (empty level): %+v", i, item.Level, item)
		}
	}
}

func TestParseResultRejectsInvalidJSON(t *testing.T) {
	if _, err := ParseResult("not json at all"); err == nil {
		t.Fatal("ParseResult() error = nil, want error")
	}
}

func TestNormalizeAmount(t *testing.T) {
	tests := map[string]int64{
		"120000":    120000,
		"120,000":   120000,
		"12万":       120000,
		"1.5万":      15000,
		"12.5w":     125000,
		"2W":        20000,
		"1亿":        100000000,
		"0.5亿":      50000000,
		" 8萬 ":      80000,
		"1,234,567": 1234567,
	}
	for input, want := range tests {
		got, err := NormalizeAmount(input)
		if err != nil {
			t.Errorf("NormalizeAmount(%q) error = %v", input, err)
			continue
		}
		if got != want {
			t.Errorf("NormalizeAmount(%q) = %d, want %d", input, got, want)
		}
	}

	for _, input := range []string{"", "abc", "-100", "12万5"} {
		if got, err := NormalizeAmount(input); err == nil {
			t.Errorf("NormalizeAmount(%q) = %d, want error", input, got)
		}
	}
}

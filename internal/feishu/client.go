package feishu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultBaseURL is the Feishu Open Platform base URL.
	DefaultBaseURL   = "https://open.feishu.cn"
	maxFeishuBodyLen = 8 * 1024 * 1024
	maxBatchRecords  = 500
)

// Config configures the Feishu client.
type Config struct {
	AppID      string
	AppSecret  string
	BaseURL    string
	HTTPClient *http.Client
}

// Client is a minimal Feishu Open Platform client for Bitable (Base).
type Client struct {
	baseURL    string
	appID      string
	appSecret  string
	httpClient *http.Client

	mu          sync.Mutex
	tenantToken string
	tokenExpiry time.Time
	now         func() time.Time
}

// APIError represents a non-zero Feishu response code or HTTP error.
type APIError struct {
	Code       int
	HTTPStatus int
	Message    string
}

func (e *APIError) Error() string {
	if e.Code != 0 {
		return fmt.Sprintf("飞书 API 错误 code=%d: %s", e.Code, e.Message)
	}
	if e.HTTPStatus != 0 {
		return fmt.Sprintf("飞书 API 返回 HTTP %d: %s", e.HTTPStatus, e.Message)
	}
	return "飞书 API 错误: " + e.Message
}

// BitableRef identifies a Bitable app and optionally a table from a URL.
type BitableRef struct {
	AppToken string
	TableID  string
}

// BitableApp describes a Feishu Bitable app.
type BitableApp struct {
	AppToken string
	Name     string
	Revision int
	TimeZone string
}

// BitableTable describes one data table in a Bitable app.
type BitableTable struct {
	ID        string
	Name      string
	Revision  int
	IsDisplay bool
}

// BitableField describes one field in a Bitable table.
type BitableField struct {
	ID        string
	Name      string
	Type      int
	UIType    string
	IsPrimary bool
	IsHidden  bool
	Property  map[string]any
}

// FieldSpec is used when creating a Bitable field or table.
type FieldSpec struct {
	FieldName string         `json:"field_name"`
	Type      int            `json:"type"`
	UIType    string         `json:"ui_type,omitempty"`
	Property  map[string]any `json:"property,omitempty"`
}

// New creates a Feishu client.
func New(cfg Config) *Client {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 45 * time.Second}
	}
	return &Client{
		baseURL:    baseURL,
		appID:      strings.TrimSpace(cfg.AppID),
		appSecret:  strings.TrimSpace(cfg.AppSecret),
		httpClient: httpClient,
		now:        time.Now,
	}
}

// TenantAccessToken returns a cached tenant_access_token, fetching a new one
// when missing or close to expiry.
func (c *Client) TenantAccessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.tenantToken != "" && c.now().Before(c.tokenExpiry) {
		return c.tenantToken, nil
	}
	if c.appID == "" || c.appSecret == "" {
		return "", errors.New("未配置飞书 App ID 或 App Secret")
	}

	payload := map[string]string{"app_id": c.appID, "app_secret": c.appSecret}
	status, raw, err := c.doRequest(ctx, http.MethodPost, "/open-apis/auth/v3/tenant_access_token/internal", payload, "")
	if err != nil {
		return "", err
	}

	var response struct {
		Code              int    `json:"code"`
		Msg               string `json:"msg"`
		TenantAccessToken string `json:"tenant_access_token"`
		Expire            int    `json:"expire"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return "", fmt.Errorf("解析飞书 token 响应失败: HTTP %d", status)
	}
	if status < 200 || status >= 300 || response.Code != 0 {
		return "", &APIError{Code: response.Code, HTTPStatus: status, Message: sanitizeMessage(response.Msg)}
	}
	if response.TenantAccessToken == "" {
		return "", errors.New("飞书未返回 tenant_access_token")
	}

	expire := response.Expire
	if expire <= 0 {
		expire = 7200
	}
	buffer := 300
	if expire <= buffer*2 {
		buffer = expire / 2
	}
	c.tenantToken = response.TenantAccessToken
	c.tokenExpiry = c.now().Add(time.Duration(expire-buffer) * time.Second)
	return c.tenantToken, nil
}

func (c *Client) invalidateToken(token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tenantToken == token {
		c.tenantToken = ""
		c.tokenExpiry = time.Time{}
	}
}

// ParseBitableURL extracts the Bitable app token from a /base/, /wiki/ or
// /bitable/ URL. The optional table query parameter is preserved in TableID.
// For a Bitable mounted in Wiki, the node token is accepted directly by the
// Bitable API.
func ParseBitableURL(rawURL string) (BitableRef, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return BitableRef{}, errors.New("飞书多维表格地址格式不正确")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return BitableRef{}, errors.New("飞书多维表格地址必须使用 http(s)")
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 2 || strings.TrimSpace(parts[1]) == "" {
		return BitableRef{}, errors.New("无法从地址中识别多维表格 token")
	}
	switch parts[0] {
	case "base", "wiki", "bitable":
		return BitableRef{
			AppToken: parts[1],
			TableID:  strings.TrimSpace(parsed.Query().Get("table")),
		}, nil
	case "sheets":
		return BitableRef{}, errors.New("这是电子表格地址，当前仅支持多维表格，请使用包含 /base/ 的链接")
	default:
		return BitableRef{}, fmt.Errorf("暂不支持该飞书文档地址类型 %q，请使用多维表格链接（/base/...）", parts[0])
	}
}

// GetBitableApp returns metadata for a Bitable app.
func (c *Client) GetBitableApp(ctx context.Context, appToken string) (BitableApp, error) {
	var data struct {
		App struct {
			AppToken string `json:"app_token"`
			Name     string `json:"name"`
			Revision int    `json:"revision"`
			TimeZone string `json:"time_zone"`
		} `json:"app"`
	}
	path := "/open-apis/bitable/v1/apps/" + url.PathEscape(appToken)
	if err := c.authedJSON(ctx, http.MethodGet, path, nil, &data); err != nil {
		return BitableApp{}, err
	}
	return BitableApp{
		AppToken: firstNonEmpty(data.App.AppToken, appToken),
		Name:     data.App.Name,
		Revision: data.App.Revision,
		TimeZone: data.App.TimeZone,
	}, nil
}

// ListTables lists all data tables in a Bitable app.
func (c *Client) ListTables(ctx context.Context, appToken string) ([]BitableTable, error) {
	tables := make([]BitableTable, 0)
	pageToken := ""
	for {
		path := "/open-apis/bitable/v1/apps/" + url.PathEscape(appToken) + "/tables?page_size=100"
		if pageToken != "" {
			path += "&page_token=" + url.QueryEscape(pageToken)
		}
		var data struct {
			Items []struct {
				TableID   string `json:"table_id"`
				Name      string `json:"name"`
				Revision  int    `json:"revision"`
				IsDisplay bool   `json:"is_display"`
			} `json:"items"`
			HasMore   bool   `json:"has_more"`
			PageToken string `json:"page_token"`
		}
		if err := c.authedJSON(ctx, http.MethodGet, path, nil, &data); err != nil {
			return nil, err
		}
		for _, item := range data.Items {
			if item.TableID == "" {
				continue
			}
			tables = append(tables, BitableTable{
				ID:        item.TableID,
				Name:      item.Name,
				Revision:  item.Revision,
				IsDisplay: item.IsDisplay,
			})
		}
		if !data.HasMore || data.PageToken == "" || data.PageToken == pageToken {
			break
		}
		pageToken = data.PageToken
	}
	return tables, nil
}

// FindTable finds a Bitable data table by exact name.
func (c *Client) FindTable(ctx context.Context, appToken, name string) (BitableTable, error) {
	tables, err := c.ListTables(ctx, appToken)
	if err != nil {
		return BitableTable{}, err
	}
	names := make([]string, 0, len(tables))
	for _, table := range tables {
		if table.Name == name {
			return table, nil
		}
		names = append(names, table.Name)
	}
	return BitableTable{}, fmt.Errorf("未找到数据表 %q（现有数据表：%s）", name, strings.Join(names, "、"))
}

// ListFields lists all fields in a Bitable data table.
func (c *Client) ListFields(ctx context.Context, appToken, tableID string) ([]BitableField, error) {
	fields := make([]BitableField, 0)
	pageToken := ""
	for {
		path := "/open-apis/bitable/v1/apps/" + url.PathEscape(appToken) + "/tables/" + url.PathEscape(tableID) + "/fields?page_size=100"
		if pageToken != "" {
			path += "&page_token=" + url.QueryEscape(pageToken)
		}
		var data struct {
			Items []struct {
				FieldID   string         `json:"field_id"`
				FieldName string         `json:"field_name"`
				Type      int            `json:"type"`
				UIType    string         `json:"ui_type"`
				IsPrimary bool           `json:"is_primary"`
				IsHidden  bool           `json:"is_hidden"`
				Property  map[string]any `json:"property"`
			} `json:"items"`
			HasMore   bool   `json:"has_more"`
			PageToken string `json:"page_token"`
		}
		if err := c.authedJSON(ctx, http.MethodGet, path, nil, &data); err != nil {
			return nil, err
		}
		for _, item := range data.Items {
			if item.FieldID == "" {
				continue
			}
			fields = append(fields, BitableField{
				ID:        item.FieldID,
				Name:      item.FieldName,
				Type:      item.Type,
				UIType:    item.UIType,
				IsPrimary: item.IsPrimary,
				IsHidden:  item.IsHidden,
				Property:  item.Property,
			})
		}
		if !data.HasMore || data.PageToken == "" || data.PageToken == pageToken {
			break
		}
		pageToken = data.PageToken
	}
	return fields, nil
}

// CreateTable creates a new Bitable data table with the given initial fields.
func (c *Client) CreateTable(ctx context.Context, appToken, name string, fields []FieldSpec) (string, error) {
	payload := map[string]any{
		"table": map[string]any{
			"name":              name,
			"default_view_name": "表格视图",
			"fields":            fields,
		},
	}
	var data struct {
		TableID string `json:"table_id"`
	}
	path := "/open-apis/bitable/v1/apps/" + url.PathEscape(appToken) + "/tables"
	if err := c.authedJSON(ctx, http.MethodPost, path, payload, &data); err != nil {
		return "", err
	}
	if data.TableID == "" {
		return "", errors.New("飞书未返回新建数据表的 table_id")
	}
	return data.TableID, nil
}

// CreateField adds a field to an existing Bitable data table.
func (c *Client) CreateField(ctx context.Context, appToken, tableID string, spec FieldSpec) (BitableField, error) {
	path := "/open-apis/bitable/v1/apps/" + url.PathEscape(appToken) + "/tables/" + url.PathEscape(tableID) + "/fields"
	return c.writeField(ctx, http.MethodPost, path, spec)
}

// UpdateField replaces an existing field definition (for example a formula
// expression). It never modifies records.
func (c *Client) UpdateField(ctx context.Context, appToken, tableID, fieldID string, spec FieldSpec) (BitableField, error) {
	path := "/open-apis/bitable/v1/apps/" + url.PathEscape(appToken) + "/tables/" + url.PathEscape(tableID) + "/fields/" + url.PathEscape(fieldID)
	return c.writeField(ctx, http.MethodPut, path, spec)
}

func (c *Client) writeField(ctx context.Context, method, path string, spec FieldSpec) (BitableField, error) {
	payload := any(spec)
	if len(spec.Property) == 0 {
		payload = struct {
			FieldName string `json:"field_name"`
			Type      int    `json:"type"`
			UIType    string `json:"ui_type,omitempty"`
		}{FieldName: spec.FieldName, Type: spec.Type, UIType: spec.UIType}
	}
	var data struct {
		Field struct {
			FieldID   string         `json:"field_id"`
			FieldName string         `json:"field_name"`
			Type      int            `json:"type"`
			UIType    string         `json:"ui_type"`
			IsPrimary bool           `json:"is_primary"`
			Property  map[string]any `json:"property"`
		} `json:"field"`
	}
	if err := c.authedJSON(ctx, method, path, payload, &data); err != nil {
		return BitableField{}, err
	}
	field := data.Field
	if field.FieldID == "" {
		return BitableField{}, fmt.Errorf("飞书未返回字段 %q 的 field_id", spec.FieldName)
	}
	return BitableField{
		ID:        field.FieldID,
		Name:      firstNonEmpty(field.FieldName, spec.FieldName),
		Type:      field.Type,
		UIType:    field.UIType,
		IsPrimary: field.IsPrimary,
		Property:  field.Property,
	}, nil
}

// BitableRecord is one record read from a Bitable data table.
type BitableRecord struct {
	ID     string
	Fields map[string]any
}

// RecordUpdate describes fields to update on one existing record.
type RecordUpdate struct {
	RecordID string
	Fields   map[string]any
}

// ListRecords returns all records in a Bitable data table (paginated). It is
// used by the uploader to find the existing row for a unique item key.
func (c *Client) ListRecords(ctx context.Context, appToken, tableID string) ([]BitableRecord, error) {
	records := make([]BitableRecord, 0)
	pageToken := ""
	for {
		path := "/open-apis/bitable/v1/apps/" + url.PathEscape(appToken) +
			"/tables/" + url.PathEscape(tableID) + "/records?page_size=500"
		if pageToken != "" {
			path += "&page_token=" + url.QueryEscape(pageToken)
		}
		var data struct {
			Items []struct {
				RecordID string         `json:"record_id"`
				ID       string         `json:"id"`
				Fields   map[string]any `json:"fields"`
			} `json:"items"`
			HasMore   bool   `json:"has_more"`
			PageToken string `json:"page_token"`
		}
		if err := c.authedJSON(ctx, http.MethodGet, path, nil, &data); err != nil {
			return nil, err
		}
		for _, item := range data.Items {
			id := firstNonEmpty(item.RecordID, item.ID)
			if id == "" {
				continue
			}
			records = append(records, BitableRecord{ID: id, Fields: item.Fields})
		}
		if !data.HasMore || data.PageToken == "" || data.PageToken == pageToken {
			break
		}
		pageToken = data.PageToken
	}
	return records, nil
}

// BatchUpdateRecords updates existing records in a Bitable table in batches of
// at most 500. It never deletes records.
func (c *Client) BatchUpdateRecords(ctx context.Context, appToken, tableID string, updates []RecordUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	for start := 0; start < len(updates); start += maxBatchRecords {
		end := start + maxBatchRecords
		if end > len(updates) {
			end = len(updates)
		}
		chunk := updates[start:end]
		payloadRecords := make([]map[string]any, 0, len(chunk))
		for _, update := range chunk {
			if strings.TrimSpace(update.RecordID) == "" {
				return errors.New("更新记录缺少 record_id")
			}
			payloadRecords = append(payloadRecords, map[string]any{
				"record_id": update.RecordID,
				"fields":    update.Fields,
			})
		}
		path := "/open-apis/bitable/v1/apps/" + url.PathEscape(appToken) +
			"/tables/" + url.PathEscape(tableID) + "/records/batch_update"
		if err := c.authedJSON(ctx, http.MethodPost, path, map[string]any{"records": payloadRecords}, nil); err != nil {
			return err
		}
	}
	return nil
}

// BatchCreateRecords appends new records to a Bitable table and returns the
// created record IDs. It never updates or deletes existing records.
func (c *Client) BatchCreateRecords(ctx context.Context, appToken, tableID string, records []map[string]any) ([]string, error) {
	if len(records) == 0 {
		return nil, errors.New("没有可新增的记录")
	}
	ids := make([]string, 0, len(records))
	for start := 0; start < len(records); start += maxBatchRecords {
		end := start + maxBatchRecords
		if end > len(records) {
			end = len(records)
		}
		chunk := records[start:end]
		payloadRecords := make([]map[string]any, 0, len(chunk))
		for _, fields := range chunk {
			payloadRecords = append(payloadRecords, map[string]any{"fields": fields})
		}
		var data struct {
			Records []struct {
				RecordID string `json:"record_id"`
				ID       string `json:"id"`
			} `json:"records"`
		}
		path := "/open-apis/bitable/v1/apps/" + url.PathEscape(appToken) + "/tables/" + url.PathEscape(tableID) + "/records/batch_create"
		if err := c.authedJSON(ctx, http.MethodPost, path, map[string]any{"records": payloadRecords}, &data); err != nil {
			return nil, err
		}
		for _, record := range data.Records {
			if id := firstNonEmpty(record.RecordID, record.ID); id != "" {
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		return nil, errors.New("飞书未返回新增记录的 record_id")
	}
	return ids, nil
}

type apiEnvelope struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

func (c *Client) authedJSON(ctx context.Context, method, path string, payload any, out any) error {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		token, err := c.TenantAccessToken(ctx)
		if err != nil {
			return err
		}
		status, raw, err := c.doRequest(ctx, method, path, payload, token)
		if err != nil {
			return err
		}

		var envelope apiEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil {
			lastErr = fmt.Errorf("解析飞书响应失败: HTTP %d", status)
			if status >= 500 && attempt == 0 {
				continue
			}
			return lastErr
		}

		if status >= 200 && status < 300 && envelope.Code == 0 {
			if out != nil && len(envelope.Data) > 0 && string(envelope.Data) != "null" {
				if err := json.Unmarshal(envelope.Data, out); err != nil {
					return fmt.Errorf("解析飞书响应数据失败: %w", err)
				}
			}
			return nil
		}

		apiErr := &APIError{Code: envelope.Code, HTTPStatus: status, Message: sanitizeMessage(envelope.Msg)}
		if apiErr.Message == "" {
			apiErr.Message = http.StatusText(status)
		}
		if attempt == 0 && isTokenError(envelope.Code, status, envelope.Msg) {
			c.invalidateToken(token)
			lastErr = apiErr
			continue
		}
		return apiErr
	}
	if lastErr != nil {
		return lastErr
	}
	return errors.New("飞书请求失败")
}

func isTokenError(code, status int, msg string) bool {
	if status == http.StatusUnauthorized {
		return true
	}
	switch code {
	case 99991661, 99991663, 99991664, 99991668, 99991677:
		return true
	}
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "token") && (strings.Contains(lower, "invalid") || strings.Contains(lower, "expired") || strings.Contains(msg, "无效") || strings.Contains(msg, "过期"))
}

func (c *Client) doRequest(ctx context.Context, method, path string, payload any, bearer string) (int, []byte, error) {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, fmt.Errorf("编码飞书请求失败: %w", err)
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return 0, nil, fmt.Errorf("创建飞书请求失败: %w", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, nil, ctx.Err()
		}
		return 0, nil, errors.New("请求飞书 API 失败，请检查网络连接")
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxFeishuBodyLen))
	if err != nil {
		return 0, nil, errors.New("读取飞书响应失败")
	}
	return resp.StatusCode, raw, nil
}

func sanitizeMessage(msg string) string {
	msg = strings.TrimSpace(msg)
	runes := []rune(msg)
	if len(runes) > 300 {
		return string(runes[:300]) + "…"
	}
	return msg
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

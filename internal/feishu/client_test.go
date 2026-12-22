package feishu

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

	"github.com/shia404/mhxy/internal/history"
)

func TestParseBitableURL(t *testing.T) {
	tests := []struct {
		input   string
		wantApp string
		wantTbl string
		wantErr bool
	}{
		{"https://example.feishu.cn/base/AppToken123?table=tblABC&view=vew1", "AppToken123", "tblABC", false},
		{"https://example.feishu.cn/wiki/WikiToken123?table=tblXYZ", "WikiToken123", "tblXYZ", false},
		{"https://example.feishu.cn/bitable/AppToken456", "AppToken456", "", false},
		{"https://example.feishu.cn/sheets/SheetToken", "", "", true},
		{"https://example.feishu.cn/docx/DocToken", "", "", true},
		{"not-a-url", "", "", true},
	}
	for _, tt := range tests {
		ref, err := ParseBitableURL(tt.input)
		if (err != nil) != tt.wantErr {
			t.Errorf("ParseBitableURL(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			continue
		}
		if err == nil && (ref.AppToken != tt.wantApp || ref.TableID != tt.wantTbl) {
			t.Errorf("ParseBitableURL(%q) = %+v, want app=%q table=%q", tt.input, ref, tt.wantApp, tt.wantTbl)
		}
	}
}

func TestBitableReadAPIAndTokenCache(t *testing.T) {
	var authCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			authCalls.Add(1)
			raw, _ := io.ReadAll(r.Body)
			var body map[string]string
			_ = json.Unmarshal(raw, &body)
			if body["app_id"] != "cli_test" || body["app_secret"] != "secret_test" {
				t.Errorf("auth body = %#v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "tenant_access_token": "t-test", "expire": 7200})
		case "/open-apis/bitable/v1/apps/app_test":
			if r.Header.Get("Authorization") != "Bearer t-test" {
				t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"app": map[string]any{
				"app_token": "app_test", "name": "梦幻西游", "revision": 3, "time_zone": "Asia/Shanghai",
			}}})
		case "/open-apis/bitable/v1/apps/app_test/tables":
			if r.URL.Query().Get("page_token") == "next" {
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{
					"items": []map[string]any{{"table_id": "tbl_other", "name": "数据表", "revision": 1}}, "has_more": false,
				}})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{
				"items":    []map[string]any{{"table_id": "tbl_upload", "name": "上传记录", "revision": 2}},
				"has_more": true, "page_token": "next",
			}})
		case "/open-apis/bitable/v1/apps/app_test/tables/tbl_upload/fields":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{
				"items": []map[string]any{
					{"field_id": "fld_key", "field_name": FieldUniqueKey, "type": 20, "ui_type": "Formula", "is_primary": true},
					{"field_id": "fld_name", "field_name": FieldItemName, "type": 1, "ui_type": "Text"},
				},
				"has_more": false,
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := New(Config{AppID: "cli_test", AppSecret: "secret_test", BaseURL: server.URL, HTTPClient: server.Client()})
	ctx := context.Background()

	app, err := client.GetBitableApp(ctx, "app_test")
	if err != nil {
		t.Fatalf("GetBitableApp() error = %v", err)
	}
	if app.Name != "梦幻西游" || app.Revision != 3 {
		t.Errorf("app = %+v", app)
	}
	tables, err := client.ListTables(ctx, "app_test")
	if err != nil {
		t.Fatalf("ListTables() error = %v", err)
	}
	if len(tables) != 2 || tables[0].ID != "tbl_upload" || tables[1].Name != "数据表" {
		t.Errorf("tables = %+v, want paginated two tables", tables)
	}
	if _, err := client.FindTable(ctx, "app_test", "不存在"); err == nil {
		t.Fatal("FindTable(missing) error = nil, want error")
	}
	fields, err := client.ListFields(ctx, "app_test", "tbl_upload")
	if err != nil {
		t.Fatalf("ListFields() error = %v", err)
	}
	if len(fields) != 2 || fields[0].Name != FieldUniqueKey || !fields[0].IsPrimary || fields[1].Type != 1 {
		t.Errorf("fields = %+v", fields)
	}
	if authCalls.Load() != 1 {
		t.Errorf("authCalls = %d, want 1 (token cached)", authCalls.Load())
	}
	client.mu.Lock()
	client.now = func() time.Time { return time.Now().Add(3 * time.Hour) }
	client.mu.Unlock()
	if _, err := client.ListTables(ctx, "app_test"); err != nil {
		t.Fatalf("ListTables() after expiry error = %v", err)
	}
	if authCalls.Load() != 2 {
		t.Errorf("authCalls = %d, want 2 after expiry", authCalls.Load())
	}
}

func TestCreateTableUpdateFieldAndRecords(t *testing.T) {
	var tableBody, fieldBody, updateFieldBody, recordsBody, updateRecordsBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "tenant_access_token": "t", "expire": 7200})
		case "/open-apis/bitable/v1/apps/app_test/tables":
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &tableBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"table_id": "tbl_new"}})
		case "/open-apis/bitable/v1/apps/app_test/tables/tbl_new/fields":
			if r.Method != http.MethodPost {
				t.Errorf("CreateField method = %s, want POST", r.Method)
			}
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &fieldBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"field": map[string]any{
				"field_id": "fld_sell", "field_name": FieldSellMin, "type": 2, "ui_type": "Number",
			}}})
		case "/open-apis/bitable/v1/apps/app_test/tables/tbl_new/fields/fld_key":
			if r.Method != http.MethodPut {
				t.Errorf("UpdateField method = %s, want PUT", r.Method)
			}
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &updateFieldBody)
			name, _ := updateFieldBody["field_name"].(string)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"field": map[string]any{
				"field_id": "fld_key", "field_name": name, "type": 20, "ui_type": "Formula",
			}}})
		case "/open-apis/bitable/v1/apps/app_test/tables/tbl_new/records":
			if r.URL.Query().Get("page_token") == "next" {
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{
					"items":    []map[string]any{{"record_id": "rec_2", "fields": map[string]any{FieldItemName: "定魂珠"}}},
					"has_more": false,
				}})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{
				"items": []map[string]any{{
					"record_id": "rec_1",
					"fields": map[string]any{
						FieldUniqueKey: []map[string]any{{"text": "制造指南书-70级-头盔", "type": "text"}},
						FieldItemName:  "制造指南书",
					},
				}},
				"has_more": true, "page_token": "next",
			}})
		case "/open-apis/bitable/v1/apps/app_test/tables/tbl_new/records/batch_create":
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &recordsBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"records": []map[string]any{
				{"record_id": "rec_1", "fields": map[string]any{}},
				{"record_id": "rec_2", "fields": map[string]any{}},
			}}})
		case "/open-apis/bitable/v1/apps/app_test/tables/tbl_new/records/batch_update":
			if r.Method != http.MethodPost {
				t.Errorf("BatchUpdateRecords method = %s, want POST", r.Method)
			}
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &updateRecordsBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := New(Config{AppID: "cli_test", AppSecret: "secret_test", BaseURL: server.URL, HTTPClient: server.Client()})
	ctx := context.Background()

	tableID, err := client.CreateTable(ctx, "app_test", "上传记录", UploadTableFields("上传记录"))
	if err != nil {
		t.Fatalf("CreateTable() error = %v", err)
	}
	if tableID != "tbl_new" {
		t.Errorf("tableID = %q, want tbl_new", tableID)
	}
	table := tableBody["table"].(map[string]any)
	if table["name"] != "上传记录" || len(table["fields"].([]any)) != len(UploadTableFields("上传记录")) {
		t.Errorf("create table body = %#v", table)
	}
	firstField := table["fields"].([]any)[0].(map[string]any)
	if firstField["field_name"] != FieldUniqueKey || firstField["type"].(float64) != 20 {
		t.Errorf("first field payload = %#v", firstField)
	}

	spec := FieldSpec{FieldName: FieldSellMin, Type: 2, Property: map[string]any{"formatter": "0"}}
	field, err := client.CreateField(ctx, "app_test", "tbl_new", spec)
	if err != nil {
		t.Fatalf("CreateField() error = %v", err)
	}
	if field.ID != "fld_sell" || field.Name != FieldSellMin || field.Type != 2 {
		t.Errorf("field = %+v", field)
	}
	if fieldBody["field_name"] != FieldSellMin || fieldBody["type"].(float64) != 2 {
		t.Errorf("field request body = %#v", fieldBody)
	}

	updated, err := client.UpdateField(ctx, "app_test", "tbl_new", "fld_key", UniqueKeyFieldSpec())
	if err != nil {
		t.Fatalf("UpdateField() error = %v", err)
	}
	if updated.ID != "fld_key" || updated.Name != FieldUniqueKey || updated.Type != 20 {
		t.Errorf("updated field = %+v", updated)
	}
	if updateFieldBody["field_name"] != FieldUniqueKey || updateFieldBody["type"].(float64) != 20 {
		t.Errorf("update field body = %#v", updateFieldBody)
	}
	if !strings.Contains(updateFieldBody["property"].(map[string]any)["formula_expression"].(string), FieldDetail) {
		t.Errorf("updated formula = %v", updateFieldBody["property"])
	}

	ids, err := client.BatchCreateRecords(ctx, "app_test", "tbl_new", []map[string]any{
		{FieldItemName: "金刚石", FieldLevel: 60, FieldSellMin: 120000, FieldSellMax: 120000},
		{FieldItemName: "定魂珠", FieldLevel: 70, FieldSellMin: 90000, FieldSellMax: 90000},
	})
	if err != nil {
		t.Fatalf("BatchCreateRecords() error = %v", err)
	}
	if len(ids) != 2 || ids[0] != "rec_1" || ids[1] != "rec_2" {
		t.Errorf("ids = %v, want rec_1, rec_2", ids)
	}
	records := recordsBody["records"].([]any)
	if len(records) != 2 {
		t.Fatalf("records payload len = %d, want 2", len(records))
	}
	fields := records[0].(map[string]any)["fields"].(map[string]any)
	if fields[FieldItemName] != "金刚石" || fields[FieldLevel].(float64) != 60 || fields[FieldSellMin].(float64) != 120000 {
		t.Errorf("record fields = %#v", fields)
	}

	err = client.BatchUpdateRecords(ctx, "app_test", "tbl_new", []RecordUpdate{
		{RecordID: "rec_1", Fields: map[string]any{FieldSellMin: 100000, FieldSellMax: 130000}},
	})
	if err != nil {
		t.Fatalf("BatchUpdateRecords() error = %v", err)
	}
	updates := updateRecordsBody["records"].([]any)
	if len(updates) != 1 || updates[0].(map[string]any)["record_id"] != "rec_1" {
		t.Fatalf("updates payload = %#v", updateRecordsBody)
	}
	updateFields := updates[0].(map[string]any)["fields"].(map[string]any)
	if updateFields[FieldSellMin].(float64) != 100000 || updateFields[FieldSellMax].(float64) != 130000 {
		t.Errorf("update fields = %#v", updateFields)
	}

	listed, err := client.ListRecords(ctx, "app_test", "tbl_new")
	if err != nil {
		t.Fatalf("ListRecords() error = %v", err)
	}
	if len(listed) != 2 || listed[0].ID != "rec_1" || listed[1].ID != "rec_2" {
		t.Fatalf("listed = %+v, want paginated 2 records", listed)
	}
	if listed[0].Fields[FieldItemName] != "制造指南书" {
		t.Errorf("listed[0] fields = %#v", listed[0].Fields)
	}
}

func TestTokenRefreshOnInvalidTokenResponse(t *testing.T) {
	var authCalls atomic.Int32
	var listCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			n := authCalls.Add(1)
			token := "t-1"
			if n > 1 {
				token = "t-2"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "tenant_access_token": token, "expire": 7200})
		case "/open-apis/bitable/v1/apps/app_test/tables":
			if listCalls.Add(1) == 1 {
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 99991663, "msg": "tenant_access_token invalid"})
				return
			}
			if r.Header.Get("Authorization") != "Bearer t-2" {
				t.Errorf("retry Authorization = %q, want Bearer t-2", r.Header.Get("Authorization"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"items": []any{}, "has_more": false}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := New(Config{AppID: "cli_test", AppSecret: "secret_test", BaseURL: server.URL, HTTPClient: server.Client()})
	if _, err := client.ListTables(context.Background(), "app_test"); err != nil {
		t.Fatalf("ListTables() error = %v", err)
	}
	if authCalls.Load() != 2 || listCalls.Load() != 2 {
		t.Errorf("authCalls=%d listCalls=%d, want 2/2", authCalls.Load(), listCalls.Load())
	}
}

func TestAPIErrorDoesNotLeakSecret(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":10003,"msg":"invalid app_secret"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	client := New(Config{AppID: "cli_test", AppSecret: "very-secret-value", BaseURL: server.URL, HTTPClient: server.Client()})
	_, err := client.TenantAccessToken(context.Background())
	if err == nil {
		t.Fatal("TenantAccessToken() error = nil, want error")
	}
	if strings.Contains(err.Error(), "very-secret-value") {
		t.Error("error message leaked app secret")
	}
}

func TestBatchUploaderUpsertsByUniqueKey(t *testing.T) {
	var createdBody, updatedBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "tenant_access_token": "t", "expire": 7200})
		case "/open-apis/bitable/v1/apps/app_test/tables":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{
				"items":    []map[string]any{{"table_id": "tbl_upload", "name": "测试服"}},
				"has_more": false,
			}})
		case "/open-apis/bitable/v1/apps/app_test/tables/tbl_upload/records":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{
				"items": []map[string]any{{
					"record_id": "rec_existing",
					"fields": map[string]any{
						FieldUniqueKey:  []map[string]any{{"text": "制造指南书-70级-头盔", "type": "text"}},
						FieldItemName:   "制造指南书",
						FieldDetail:     "头盔",
						FieldLevel:      "70",
						FieldSellMin:    100000,
						FieldSellMax:    "120000",
						FieldBuyMin:     90000,
						FieldBuyMax:     95000,
						FieldCapturedAt: "2026-12-22 22:00:00",
						FieldBatchID:    "old-batch",
					},
				}},
				"has_more": false,
			}})
		case "/open-apis/bitable/v1/apps/app_test/tables/tbl_upload/records/batch_update":
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &updatedBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{}})
		case "/open-apis/bitable/v1/apps/app_test/tables/tbl_upload/records/batch_create":
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &createdBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"records": []map[string]any{
				{"record_id": "rec_new_1"}, {"record_id": "rec_new_2"}, {"record_id": "rec_new_3"},
			}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := New(Config{AppID: "cli_test", AppSecret: "secret_test", BaseURL: server.URL, HTTPClient: server.Client()})
	uploader := NewBatchUploader(client, "https://example.feishu.cn/wiki/app_test")
	items := []history.Item{
		{StallType: "normal", ItemName: "制造指南书", Detail: "头盔", Level: 70, Price: 110000},
		{StallType: "normal", ItemName: "制造指南书", Detail: "头盔", Level: 70, Price: 130000},
		{StallType: "buying", ItemName: "制造指南书", Detail: "头盔", Level: 70, Price: 85000},
		{StallType: "buying", ItemName: "制造指南书", Detail: "头盔", Level: 70, Price: 97000},
		{StallType: "normal", ItemName: "金刚石", Detail: "", Level: 60, Price: 50000},
		{StallType: "normal", ItemName: "金柳露", Detail: "", Level: 0, Price: 1000},
		{StallType: "unknown", ItemName: "未知物品", Detail: "", Level: 10, Price: 1},
	}
	rangeID, err := uploader.AppendBatch(context.Background(), "batch-1", "2026-12-22 21:00:00", "测试服", items)
	if err != nil {
		t.Fatalf("AppendBatch() error = %v", err)
	}
	if rangeID != "tbl_upload:rec_existing,rec_new_1,rec_new_2,rec_new_3" {
		t.Errorf("rangeID = %q, want tbl_upload:rec_existing,rec_new_1,rec_new_2,rec_new_3", rangeID)
	}

	updates := updatedBody["records"].([]any)
	if len(updates) != 1 {
		t.Fatalf("updates len = %d, want 1", len(updates))
	}
	update := updates[0].(map[string]any)
	if update["record_id"] != "rec_existing" {
		t.Errorf("update record_id = %v", update["record_id"])
	}
	uf := update["fields"].(map[string]any)
	if uf[FieldSellMin].(float64) != 100000 || uf[FieldSellMax].(float64) != 130000 ||
		uf[FieldBuyMin].(float64) != 85000 || uf[FieldBuyMax].(float64) != 97000 {
		t.Errorf("updated price fields = %#v", uf)
	}
	if uf[FieldCapturedAt] != "2026-12-22 21:00:00" || uf[FieldBatchID] != "batch-1" {
		t.Errorf("updated metadata = %#v", uf)
	}
	if _, exists := uf[FieldItemName]; exists {
		t.Errorf("update should not rewrite item identity: %#v", uf)
	}

	creates := createdBody["records"].([]any)
	if len(creates) != 3 {
		t.Fatalf("creates len = %d, want 3", len(creates))
	}
	first := creates[0].(map[string]any)["fields"].(map[string]any)
	if first[FieldItemName] != "金刚石" || first[FieldDetail] != "" || first[FieldLevel].(float64) != 60 ||
		first[FieldSellMin].(float64) != 50000 || first[FieldSellMax].(float64) != 50000 {
		t.Errorf("first create fields = %#v", first)
	}
	if _, has := first[FieldBuyMin]; has {
		t.Errorf("first create should not contain buying fields: %#v", first)
	}
	noLevel := creates[1].(map[string]any)["fields"].(map[string]any)
	if noLevel[FieldItemName] != "金柳露" || noLevel[FieldSellMin].(float64) != 1000 || noLevel[FieldSellMax].(float64) != 1000 {
		t.Errorf("zero-level create fields = %#v", noLevel)
	}
	if _, has := noLevel[FieldLevel]; has {
		t.Errorf("zero level should be omitted from create fields: %#v", noLevel)
	}
	third := creates[2].(map[string]any)["fields"].(map[string]any)
	if third[FieldItemName] != "未知物品" || third[FieldLevel].(float64) != 10 {
		t.Errorf("third create fields = %#v", third)
	}
	if _, has := third[FieldSellMin]; has {
		t.Errorf("unknown stall should not set sell fields: %#v", third)
	}

	if _, err := uploader.AppendBatch(context.Background(), "batch-1", "2026-12-22 21:00:00", "测试服", nil); err == nil {
		t.Fatal("AppendBatch(empty) error = nil, want error")
	}
	if _, err := uploader.AppendBatch(context.Background(), "batch-1", "2026-12-22 21:00:00", "bad:table", items); err == nil {
		t.Fatal("AppendBatch(invalid server) error = nil, want error")
	}
	if _, err := NewBatchUploader(client, "https://example.feishu.cn/sheets/sheet-token").AppendBatch(context.Background(), "b", "t", "测试服", items); err == nil {
		t.Fatal("AppendBatch(sheets URL) error = nil, want unsupported URL error")
	}
}

func TestBatchUploaderCreatesMissingServerTable(t *testing.T) {
	var createTableBody, updateFieldBody, createRecordsBody map[string]any
	createdTable := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "tenant_access_token": "t", "expire": 7200})
		case "/open-apis/bitable/v1/apps/app_test/tables":
			if r.Method == http.MethodPost {
				raw, _ := io.ReadAll(r.Body)
				_ = json.Unmarshal(raw, &createTableBody)
				createdTable = true
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"table_id": "tbl_new"}})
				return
			}
			items := []map[string]any{{"table_id": "tbl_other", "name": "数据表"}}
			if createdTable {
				items = append(items, map[string]any{"table_id": "tbl_new", "name": "畅玩服-梦幻西游"})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"items": items, "has_more": false}})
		case "/open-apis/bitable/v1/apps/app_test/tables/tbl_new/fields":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{
				"items": []map[string]any{
					{"field_id": "fld_key", "field_name": FieldUniqueKey, "type": 20, "is_primary": true},
					{"field_id": "fld_name", "field_name": FieldItemName, "type": 1},
				},
				"has_more": false,
			}})
		case "/open-apis/bitable/v1/apps/app_test/tables/tbl_new/fields/fld_key":
			if r.Method != http.MethodPut {
				t.Errorf("UpdateField method = %s, want PUT", r.Method)
			}
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &updateFieldBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"field": map[string]any{
				"field_id": "fld_key", "field_name": FieldUniqueKey, "type": 20, "ui_type": "Formula",
			}}})
		case "/open-apis/bitable/v1/apps/app_test/tables/tbl_new/records":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{
				"items": []map[string]any{}, "has_more": false,
			}})
		case "/open-apis/bitable/v1/apps/app_test/tables/tbl_new/records/batch_create":
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &createRecordsBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{
				"records": []map[string]any{{"record_id": "rec_new"}},
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := New(Config{AppID: "cli_test", AppSecret: "secret_test", BaseURL: server.URL, HTTPClient: server.Client()})
	uploader := NewBatchUploader(client, "https://example.feishu.cn/wiki/app_test")
	rangeID, err := uploader.AppendBatch(context.Background(), "batch-1", "2026-12-22 21:00:00", "畅玩服-梦幻西游", []history.Item{
		{StallType: "normal", ItemName: "制造指南书", Detail: "头盔", Level: 70, Price: 120000},
	})
	if err != nil {
		t.Fatalf("AppendBatch() error = %v", err)
	}
	if rangeID != "tbl_new:rec_new" {
		t.Errorf("rangeID = %q, want tbl_new:rec_new", rangeID)
	}
	table := createTableBody["table"].(map[string]any)
	if table["name"] != "畅玩服-梦幻西游" || len(table["fields"].([]any)) != len(UploadTableFields("畅玩服-梦幻西游")) {
		t.Errorf("create table body = %#v", table)
	}
	firstField := table["fields"].([]any)[0].(map[string]any)
	if firstField["field_name"] != FieldUniqueKey || firstField["type"].(float64) != 20 {
		t.Errorf("first field = %#v, want unique index formula", firstField)
	}
	if updateFieldBody["field_name"] != FieldUniqueKey || updateFieldBody["type"].(float64) != 20 {
		t.Errorf("update field body = %#v", updateFieldBody)
	}
	records := createRecordsBody["records"].([]any)
	if len(records) != 1 {
		t.Fatalf("created records len = %d, want 1", len(records))
	}
	fields := records[0].(map[string]any)["fields"].(map[string]any)
	if fields[FieldItemName] != "制造指南书" || fields[FieldDetail] != "头盔" || fields[FieldLevel].(float64) != 70 {
		t.Errorf("created fields = %#v", fields)
	}
}

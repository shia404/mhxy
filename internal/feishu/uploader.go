package feishu

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/shia404/mhxy/internal/history"
)

// BatchUploader upserts recognized batches into the configured Bitable data
// table. There is at most one row per unique item key (物品名称+等级+物品详情):
// existing rows have their four price range fields and metadata updated, while
// missing keys are created. It never deletes records.
type BatchUploader struct {
	client     *Client
	bitableURL string

	mu       sync.Mutex
	resolved *BitableRef
}

// NewBatchUploader creates an uploader for one Bitable app. The target table is
// selected dynamically from the recognized server name.
func NewBatchUploader(client *Client, bitableURL string) *BatchUploader {
	return &BatchUploader{
		client:     client,
		bitableURL: strings.TrimSpace(bitableURL),
	}
}

type priceGroup struct {
	itemName string
	detail   string
	level    int
	hasSell  bool
	sellMin  int64
	sellMax  int64
	hasBuy   bool
	buyMin   int64
	buyMax   int64
}

func (g *priceGroup) add(stallType string, price int64) {
	switch normalizeStallType(stallType) {
	case "normal":
		if !g.hasSell || price < g.sellMin {
			g.sellMin = price
		}
		if !g.hasSell || price > g.sellMax {
			g.sellMax = price
		}
		g.hasSell = true
	case "buying":
		if !g.hasBuy || price < g.buyMin {
			g.buyMin = price
		}
		if !g.hasBuy || price > g.buyMax {
			g.buyMax = price
		}
		g.hasBuy = true
	}
}

// AppendBatch upserts the recognized items by unique item key into the table
// named after the recognized server (creating the standard table when missing)
// and returns the touched remote record identifier string (table_id:record_id,...).
func (u *BatchUploader) AppendBatch(ctx context.Context, batchID, capturedAt, server string, items []history.Item) (string, error) {
	if u.client == nil {
		return "", errors.New("飞书客户端未初始化")
	}
	if u.bitableURL == "" {
		return "", errors.New("未配置飞书多维表格地址（config.yaml 的 feishu.bitable_url）")
	}
	tableName := strings.TrimSpace(server)
	if err := ValidateTableName(tableName); err != nil {
		return "", err
	}
	if len(items) == 0 {
		return "", errors.New("没有可上传的物品记录")
	}

	ref, err := u.resolve()
	if err != nil {
		return "", err
	}
	table, err := u.ensureServerTable(ctx, ref.AppToken, tableName)
	if err != nil {
		return "", err
	}

	groups, order := groupItemsByKey(items)
	if len(order) == 0 {
		return "", errors.New("没有可上传的有效物品记录")
	}

	records, err := u.client.ListRecords(ctx, ref.AppToken, table.ID)
	if err != nil {
		return "", err
	}
	existing := make(map[string]BitableRecord, len(records))
	for _, record := range records {
		key := recordUniqueKey(record)
		if key == "" {
			continue
		}
		if _, ok := existing[key]; !ok {
			existing[key] = record
		}
	}

	updates := make([]RecordUpdate, 0, len(order))
	creates := make([]map[string]any, 0, len(order))
	updatedIDs := make([]string, 0, len(order))
	for _, key := range order {
		group := groups[key]
		if record, ok := existing[key]; ok {
			fields := map[string]any{
				FieldCapturedAt: capturedAt,
				FieldBatchID:    batchID,
			}
			if group.hasSell {
				minV, maxV := group.sellMin, group.sellMax
				if v, ok := numberValue(record.Fields[FieldSellMin]); ok && v < minV {
					minV = v
				}
				if v, ok := numberValue(record.Fields[FieldSellMax]); ok && v > maxV {
					maxV = v
				}
				fields[FieldSellMin] = minV
				fields[FieldSellMax] = maxV
			}
			if group.hasBuy {
				minV, maxV := group.buyMin, group.buyMax
				if v, ok := numberValue(record.Fields[FieldBuyMin]); ok && v < minV {
					minV = v
				}
				if v, ok := numberValue(record.Fields[FieldBuyMax]); ok && v > maxV {
					maxV = v
				}
				fields[FieldBuyMin] = minV
				fields[FieldBuyMax] = maxV
			}
			updates = append(updates, RecordUpdate{RecordID: record.ID, Fields: fields})
			updatedIDs = append(updatedIDs, record.ID)
			continue
		}

		fields := map[string]any{
			FieldItemName:   group.itemName,
			FieldDetail:     group.detail,
			FieldCapturedAt: capturedAt,
			FieldBatchID:    batchID,
		}
		if group.level > 0 {
			fields[FieldLevel] = group.level
		}
		if group.hasSell {
			fields[FieldSellMin] = group.sellMin
			fields[FieldSellMax] = group.sellMax
		}
		if group.hasBuy {
			fields[FieldBuyMin] = group.buyMin
			fields[FieldBuyMax] = group.buyMax
		}
		creates = append(creates, fields)
	}

	if err := u.client.BatchUpdateRecords(ctx, ref.AppToken, table.ID, updates); err != nil {
		return "", err
	}
	var createdIDs []string
	if len(creates) > 0 {
		createdIDs, err = u.client.BatchCreateRecords(ctx, ref.AppToken, table.ID, creates)
		if err != nil {
			return "", err
		}
	}

	ids := make([]string, 0, len(updatedIDs)+len(createdIDs))
	ids = append(ids, updatedIDs...)
	ids = append(ids, createdIDs...)
	if len(ids) == 0 {
		return "", errors.New("飞书未返回写入的记录 ID")
	}
	return fmt.Sprintf("%s:%s", table.ID, strings.Join(ids, ",")), nil
}

func (u *BatchUploader) ensureServerTable(ctx context.Context, appToken, tableName string) (BitableTable, error) {
	tables, err := u.client.ListTables(ctx, appToken)
	if err != nil {
		return BitableTable{}, err
	}
	for _, table := range tables {
		if table.Name == tableName {
			return table, nil
		}
	}
	tableID, err := u.client.CreateTable(ctx, appToken, tableName, UploadTableFields(tableName))
	if err != nil {
		return BitableTable{}, fmt.Errorf("创建区服数据表 %q 失败: %w", tableName, err)
	}
	fields, err := u.client.ListFields(ctx, appToken, tableID)
	if err != nil {
		return BitableTable{}, fmt.Errorf("读取区服数据表 %q 字段失败: %w", tableName, err)
	}
	for i := range fields {
		if fields[i].Name == FieldUniqueKey {
			if _, err := u.client.UpdateField(ctx, appToken, tableID, fields[i].ID, UniqueKeyFieldSpec()); err != nil {
				return BitableTable{}, fmt.Errorf("初始化区服数据表 %q 唯一索引公式失败: %w", tableName, err)
			}
			break
		}
	}
	return BitableTable{ID: tableID, Name: tableName}, nil
}

func groupItemsByKey(items []history.Item) (map[string]*priceGroup, []string) {
	groups := make(map[string]*priceGroup, len(items))
	order := make([]string, 0, len(items))
	for _, item := range items {
		name := strings.TrimSpace(item.ItemName)
		detail := strings.TrimSpace(item.Detail)
		if name == "" {
			continue
		}
		key := BuildUniqueKey(name, detail, item.Level)
		group, ok := groups[key]
		if !ok {
			group = &priceGroup{itemName: name, detail: detail, level: item.Level}
			groups[key] = group
			order = append(order, key)
		}
		group.add(item.StallType, item.Price)
	}
	return groups, order
}

func recordUniqueKey(record BitableRecord) string {
	if key := fieldText(record.Fields[FieldUniqueKey]); key != "" {
		return key
	}
	name := fieldText(record.Fields[FieldItemName])
	if name == "" {
		return ""
	}
	detail := fieldText(record.Fields[FieldDetail])
	level, _ := numberValue(record.Fields[FieldLevel])
	return BuildUniqueKey(name, detail, int(level))
}

func fieldText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case []any:
		var sb strings.Builder
		for _, item := range x {
			if m, ok := item.(map[string]any); ok {
				if s, ok := m["text"].(string); ok {
					sb.WriteString(s)
				}
			}
		}
		return strings.TrimSpace(sb.String())
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "true"
		}
		return "false"
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func numberValue(v any) (int64, bool) {
	switch x := v.(type) {
	case nil:
		return 0, false
	case float64:
		return int64(x), true
	case int:
		return int64(x), true
	case int64:
		return x, true
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, false
		}
		return int64(f), true
	}
	return 0, false
}

func normalizeStallType(stallType string) string {
	switch strings.ToLower(strings.TrimSpace(stallType)) {
	case "normal", "普通", "普通摊位", "sell", "selling", "sale":
		return "normal"
	case "buying", "buy", "收购", "收购摊位":
		return "buying"
	default:
		return "unknown"
	}
}

func (u *BatchUploader) resolve() (*BitableRef, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.resolved != nil {
		return u.resolved, nil
	}
	ref, err := ParseBitableURL(u.bitableURL)
	if err != nil {
		return nil, err
	}
	u.resolved = &ref
	return u.resolved, nil
}

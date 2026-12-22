package feishu

import (
	"fmt"
	"strings"
)

// Bitable field names used by the uploader and the setup tool. The client
// writes item information, four price range fields and metadata; 唯一索引 is a
// document-side formula field used as the table's index column.
const (
	FieldUniqueKey  = "唯一索引"
	FieldItemName   = "物品名称"
	FieldDetail     = "物品详情"
	FieldLevel      = "等级"
	FieldSellMin    = "摊位售卖最低价"
	FieldSellMax    = "摊位售卖最高价"
	FieldBuyMin     = "摊位收购最低价"
	FieldBuyMax     = "摊位收购最高价"
	FieldCapturedAt = "截图时间"
	FieldBatchID    = "批次ID"
	FieldSequence   = "记录序号"
)

// UploadBaseFields returns all non-formula fields used by the upload table.
func UploadBaseFields() []FieldSpec {
	return []FieldSpec{
		itemNameSpec(),
		detailSpec(),
		levelSpec(),
		numberSpec(FieldSellMin),
		numberSpec(FieldSellMax),
		numberSpec(FieldBuyMin),
		numberSpec(FieldBuyMax),
		{FieldName: FieldCapturedAt, Type: 1},
		{FieldName: FieldBatchID, Type: 1},
		sequenceSpec(),
	}
}

func itemNameSpec() FieldSpec {
	return FieldSpec{FieldName: FieldItemName, Type: 1}
}

func detailSpec() FieldSpec {
	return FieldSpec{FieldName: FieldDetail, Type: 1}
}

func levelSpec() FieldSpec {
	return FieldSpec{FieldName: FieldLevel, Type: 2, Property: map[string]any{"formatter": "0"}}
}

func numberSpec(name string) FieldSpec {
	return FieldSpec{FieldName: name, Type: 2, Property: map[string]any{"formatter": "0"}}
}

func sequenceSpec() FieldSpec {
	return FieldSpec{
		FieldName: FieldSequence,
		Type:      1005,
		Property: map[string]any{
			"auto_serial": map[string]any{
				"type":    "auto_increment_number",
				"options": []map[string]any{{"type": "system_number", "value": "6"}},
			},
		},
	}
}

// UniqueKeyFieldSpec returns the formula field used as the table's index
// column. Its value is 物品名称-等级级[-物品详情] (for example
// 制造指南书-70级-头盔); the detail suffix is omitted when 物品详情 is empty.
func UniqueKeyFieldSpec() FieldSpec {
	return formulaTextSpec(FieldUniqueKey, uniqueKeyFormula())
}

func uniqueKeyFormula() string {
	return fmt.Sprintf(
		`IF([%s]>0,IF([%s]="",[%s]&"-"&[%s]&"级",[%s]&"-"&[%s]&"级"&"-"&[%s]),IF([%s]="",[%s],[%s]&"-"&[%s]))`,
		FieldLevel,
		FieldDetail, FieldItemName, FieldLevel, FieldItemName, FieldLevel, FieldDetail,
		FieldDetail, FieldItemName, FieldItemName, FieldDetail,
	)
}

// BuildUniqueKey builds the same key value as uniqueKeyFormula in Go code,
// used for matching existing records before updating them. A zero level means
// the item has no level and is omitted from the key.
func BuildUniqueKey(itemName, detail string, level int) string {
	name := strings.TrimSpace(itemName)
	detail = strings.TrimSpace(detail)
	key := name
	if level > 0 {
		key += fmt.Sprintf("-%d级", level)
	}
	if detail != "" {
		key += "-" + detail
	}
	return key
}

// ValidateTableName checks that a server name can be used as a Bitable table
// name.
func ValidateTableName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return fmt.Errorf("区服名称不能为空")
	}
	if len([]rune(trimmed)) > 100 {
		return fmt.Errorf("区服名称 %q 过长，无法作为数据表名称", trimmed)
	}
	if strings.ContainsAny(trimmed, `/\\?*:[]`) {
		return fmt.Errorf("区服名称 %q 包含不能用于数据表名称的字符", trimmed)
	}
	return nil
}

func formulaTextSpec(name, expression string) FieldSpec {
	return FieldSpec{
		FieldName: name,
		Type:      20,
		Property:  map[string]any{"formula_expression": expression},
	}
}

// UploadTableFields returns every field for a newly created upload table in
// the intended display order: 唯一索引 first (the primary/index column), item
// information, four price range fields, then screenshot time, batch ID and
// record sequence.
func UploadTableFields(tableName string) []FieldSpec {
	_ = tableName
	fields := []FieldSpec{UniqueKeyFieldSpec()}
	return append(fields, UploadBaseFields()...)
}

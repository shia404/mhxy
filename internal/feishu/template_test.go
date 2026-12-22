package feishu

import (
	"strings"
	"testing"
)

func TestUploadBaseFields(t *testing.T) {
	fields := UploadBaseFields()
	wantNames := []string{
		FieldItemName, FieldDetail, FieldLevel,
		FieldSellMin, FieldSellMax, FieldBuyMin, FieldBuyMax,
		FieldCapturedAt, FieldBatchID, FieldSequence,
	}
	wantTypes := []int{1, 1, 2, 2, 2, 2, 2, 1, 1, 1005}
	if len(fields) != len(wantNames) {
		t.Fatalf("len(UploadBaseFields) = %d, want %d", len(fields), len(wantNames))
	}
	for i := range wantNames {
		if fields[i].FieldName != wantNames[i] || fields[i].Type != wantTypes[i] {
			t.Errorf("field[%d] = %s/%d, want %s/%d", i, fields[i].FieldName, fields[i].Type, wantNames[i], wantTypes[i])
		}
	}
	for _, idx := range []int{2, 3, 4, 5, 6} {
		if fields[idx].Property["formatter"] != "0" {
			t.Errorf("number field %s formatter = %v, want 0", fields[idx].FieldName, fields[idx].Property["formatter"])
		}
	}
	if _, ok := fields[9].Property["auto_serial"]; !ok {
		t.Errorf("auto serial property missing: %#v", fields[9].Property)
	}
}

func TestUploadTableFieldsOrder(t *testing.T) {
	fields := UploadTableFields("上传记录")
	wantNames := []string{
		FieldUniqueKey,
		FieldItemName, FieldDetail, FieldLevel,
		FieldSellMin, FieldSellMax, FieldBuyMin, FieldBuyMax,
		FieldCapturedAt, FieldBatchID, FieldSequence,
	}
	if len(fields) != len(wantNames) {
		t.Fatalf("len(UploadTableFields) = %d, want %d", len(fields), len(wantNames))
	}
	for i := range wantNames {
		if fields[i].FieldName != wantNames[i] {
			t.Errorf("field[%d] = %q, want %q", i, fields[i].FieldName, wantNames[i])
		}
	}
	if fields[0].Type != 20 || fields[0].Property["formula_expression"] == nil {
		t.Errorf("unique key field = %+v, want formula for index column", fields[0])
	}
	expr := fields[0].Property["formula_expression"].(string)
	for _, want := range []string{"[物品名称]", "[等级]", "级", "[物品详情]"} {
		if !strings.Contains(expr, want) {
			t.Errorf("unique key formula missing %q: %s", want, expr)
		}
	}
	if fields[len(fields)-1].Type != 1005 {
		t.Errorf("last field type = %d, want auto number", fields[len(fields)-1].Type)
	}
}

func TestBuildUniqueKey(t *testing.T) {
	tests := []struct {
		name, detail string
		level        int
		want         string
	}{
		{"制造指南书", "头盔", 70, "制造指南书-70级-头盔"},
		{" 金刚石 ", "", 60, "金刚石-60级"},
		{"上古锻造图策", "  ", 115, "上古锻造图策-115级"},
		{"金柳露", "", 0, "金柳露"},
		{"制造指南书", "头盔", 0, "制造指南书-头盔"},
	}
	for _, tt := range tests {
		if got := BuildUniqueKey(tt.name, tt.detail, tt.level); got != tt.want {
			t.Errorf("BuildUniqueKey(%q,%q,%d) = %q, want %q", tt.name, tt.detail, tt.level, got, tt.want)
		}
	}
}

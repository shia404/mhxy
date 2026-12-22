// Command feishu-setup inspects the configured Bitable (Base) and optionally
// creates/prepares a server table or updates its 唯一索引 formula. The client
// itself also creates missing server tables automatically at runtime.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/shia404/mhxy/internal/feishu"
	"gopkg.in/yaml.v3"
)

type config struct {
	Feishu struct {
		AppID      string `yaml:"app_id"`
		BitableURL string `yaml:"bitable_url"`
	} `yaml:"feishu"`
	Secrets struct {
		FeishuAppSecret string `yaml:"feishu_app_secret"`
	} `yaml:"secrets"`
}

const usage = "用法: go run ./cmd/feishu-setup [inspect [表名]|apply <表名>|upgrade-formulas <表名>]"

func main() {
	mode := "inspect"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	tableName := ""
	if len(os.Args) > 2 {
		tableName = strings.TrimSpace(os.Args[2])
	}
	if mode != "inspect" && mode != "apply" && mode != "upgrade-formulas" {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if (mode == "apply" || mode == "upgrade-formulas") && tableName == "" {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}

	cfg, err := loadConfig("config.yaml")
	if err != nil {
		log.Fatalf("读取配置失败: %v", err)
	}
	ref, err := feishu.ParseBitableURL(cfg.Feishu.BitableURL)
	if err != nil {
		log.Fatalf("解析多维表格地址失败: %v", err)
	}
	client := feishu.New(feishu.Config{
		AppID:      cfg.Feishu.AppID,
		AppSecret:  cfg.Secrets.FeishuAppSecret,
		HTTPClient: &http.Client{Timeout: 60 * time.Second},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	app, err := client.GetBitableApp(ctx, ref.AppToken)
	if err != nil {
		log.Fatalf("访问多维表格失败: %v", err)
	}
	fmt.Printf("多维表格: %s（revision=%d）\n", app.Name, app.Revision)

	switch mode {
	case "inspect":
		if err := inspect(ctx, client, ref, tableName); err != nil {
			log.Fatalf("检查多维表格失败: %v", err)
		}
	case "apply":
		if err := applyTemplate(ctx, client, ref, tableName); err != nil {
			log.Fatalf("初始化数据表失败: %v", err)
		}
	case "upgrade-formulas":
		if err := upgradeFormulas(ctx, client, ref, tableName); err != nil {
			log.Fatalf("更新公式字段失败: %v", err)
		}
	}
}

func loadConfig(path string) (config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return config{}, err
	}
	var cfg config
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return config{}, err
	}
	if strings.TrimSpace(cfg.Feishu.AppID) == "" || strings.TrimSpace(cfg.Secrets.FeishuAppSecret) == "" {
		return config{}, errors.New("config.yaml 缺少 feishu.app_id 或 secrets.feishu_app_secret")
	}
	if strings.TrimSpace(cfg.Feishu.BitableURL) == "" {
		return config{}, errors.New("config.yaml 缺少 feishu.bitable_url")
	}
	return cfg, nil
}

func inspect(ctx context.Context, client *feishu.Client, ref feishu.BitableRef, tableName string) error {
	tables, err := client.ListTables(ctx, ref.AppToken)
	if err != nil {
		return err
	}
	fmt.Printf("数据表数量: %d\n", len(tables))
	var target *feishu.BitableTable
	for i := range tables {
		mark := ""
		if tableName != "" && tables[i].Name == tableName {
			mark = "  [目标]"
			target = &tables[i]
		}
		fmt.Printf("- %s (id=%s, revision=%d)%s\n", tables[i].Name, tables[i].ID, tables[i].Revision, mark)
	}
	if tableName == "" {
		fmt.Println("\n可使用 go run ./cmd/feishu-setup inspect <表名> 查看指定数据表字段。")
		return nil
	}
	if target == nil {
		return fmt.Errorf("未找到数据表 %q", tableName)
	}
	fields, err := client.ListFields(ctx, ref.AppToken, target.ID)
	if err != nil {
		return err
	}
	fmt.Printf("\n[%s] 字段数量: %d\n", target.Name, len(fields))
	for _, field := range fields {
		extra := ""
		if expr, ok := field.Property["formula_expression"].(string); ok && expr != "" {
			extra = " formula=" + expr
		}
		fmt.Printf("- %s (id=%s, type=%d, ui_type=%s, primary=%v)%s\n", field.Name, field.ID, field.Type, field.UIType, field.IsPrimary, extra)
	}
	return nil
}

func applyTemplate(ctx context.Context, client *feishu.Client, ref feishu.BitableRef, tableName string) error {
	if err := feishu.ValidateTableName(tableName); err != nil {
		return err
	}
	tables, err := client.ListTables(ctx, ref.AppToken)
	if err != nil {
		return err
	}
	var target *feishu.BitableTable
	for i := range tables {
		if tables[i].Name == tableName {
			target = &tables[i]
			break
		}
	}
	if target == nil {
		fields := feishu.UploadTableFields(tableName)
		tableID, err := client.CreateTable(ctx, ref.AppToken, tableName, fields)
		if err != nil {
			return fmt.Errorf("创建数据表 %q 失败: %w", tableName, err)
		}
		createdFields, err := client.ListFields(ctx, ref.AppToken, tableID)
		if err != nil {
			return fmt.Errorf("读取新建数据表字段失败: %w", err)
		}
		for i := range createdFields {
			if createdFields[i].Name == feishu.FieldUniqueKey {
				if _, err := client.UpdateField(ctx, ref.AppToken, tableID, createdFields[i].ID, feishu.UniqueKeyFieldSpec()); err != nil {
					return fmt.Errorf("初始化唯一索引公式失败: %w", err)
				}
				break
			}
		}
		fmt.Printf("已新建数据表: %s (id=%s, 字段数=%d)\n", tableName, tableID, len(fields))
		return nil
	}

	fields, err := client.ListFields(ctx, ref.AppToken, target.ID)
	if err != nil {
		return err
	}
	existing := make(map[string]feishu.BitableField, len(fields))
	for _, field := range fields {
		existing[field.Name] = field
	}
	for _, spec := range feishu.UploadBaseFields() {
		if field, ok := existing[spec.FieldName]; ok {
			if field.Type != spec.Type {
				return fmt.Errorf("字段 %q 已存在但类型为 %d（模板要求 %d）；为避免破坏现有结构已停止，请手动核对", spec.FieldName, field.Type, spec.Type)
			}
			continue
		}
		if _, err := client.CreateField(ctx, ref.AppToken, target.ID, spec); err != nil {
			return fmt.Errorf("补充字段 %q 失败: %w", spec.FieldName, err)
		}
		fmt.Printf("已补充字段: %s (type=%d)\n", spec.FieldName, spec.Type)
	}
	fmt.Println("数据表检查完成；缺失字段已按需补充，已有数据不会被覆盖。")
	return nil
}

// upgradeFormulas explicitly updates the 唯一索引 formula field definition to
// the current template. It only changes that formula definition and never
// touches records or other fields.
func upgradeFormulas(ctx context.Context, client *feishu.Client, ref feishu.BitableRef, tableName string) error {
	table, err := client.FindTable(ctx, ref.AppToken, tableName)
	if err != nil {
		return fmt.Errorf("未找到数据表 %q，请先执行 go run ./cmd/feishu-setup apply %s: %w", tableName, tableName, err)
	}
	fields, err := client.ListFields(ctx, ref.AppToken, table.ID)
	if err != nil {
		return err
	}
	var target *feishu.BitableField
	for i := range fields {
		if fields[i].Name == feishu.FieldUniqueKey {
			target = &fields[i]
			break
		}
	}
	if target == nil {
		return fmt.Errorf("缺少索引公式字段 %q，请先执行 go run ./cmd/feishu-setup apply %s", feishu.FieldUniqueKey, tableName)
	}
	if target.Type != 20 {
		return fmt.Errorf("字段 %q 类型为 %d（公式字段要求 20），为避免破坏现有结构已停止", feishu.FieldUniqueKey, target.Type)
	}
	if _, err := client.UpdateField(ctx, ref.AppToken, table.ID, target.ID, feishu.UniqueKeyFieldSpec()); err != nil {
		return fmt.Errorf("更新公式字段 %q 失败: %w", feishu.FieldUniqueKey, err)
	}
	fmt.Printf("已更新公式字段: %s (%s)\n", feishu.FieldUniqueKey, tableName)
	fmt.Println("索引公式已更新为当前模板；不改动记录数据。")
	return nil
}

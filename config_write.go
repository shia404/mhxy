package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// saveHotkey updates only screenshot.hotkey in the YAML config file. All other
// fields, secrets and comments are preserved. When the file does not exist (or
// is empty), a new config with default values and the new hotkey is created.
func saveHotkey(path, hotkey string) error {
	hotkey = strings.TrimSpace(hotkey)
	if hotkey == "" {
		return errors.New("快捷键不能为空")
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return errors.New("配置文件路径为空")
	}

	data, err := os.ReadFile(path)
	fileMode := os.FileMode(0o600)
	if err == nil {
		if info, statErr := os.Stat(path); statErr == nil {
			fileMode = info.Mode().Perm()
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("读取配置文件失败: %w", err)
	}

	if len(bytes.TrimSpace(data)) == 0 {
		cfg, err := defaultRuntimeConfig()
		if err != nil {
			return err
		}
		cfg.Screenshot.Hotkey = hotkey
		encoded, err := yaml.Marshal(cfg)
		if err != nil {
			return fmt.Errorf("生成配置内容失败: %w", err)
		}
		return writeConfigAtomic(path, encoded, fileMode)
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("解析配置文件失败: %w", err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return errors.New("配置文件根节点无效")
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return errors.New("配置文件根节点必须是映射")
	}

	screenshotNode := mappingValue(root, "screenshot")
	if screenshotNode == nil {
		screenshotNode = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		root.Content = append(root.Content, scalarNode("screenshot"), screenshotNode)
	} else {
		if screenshotNode.Kind == yaml.AliasNode && screenshotNode.Alias != nil {
			screenshotNode = screenshotNode.Alias
		}
		if screenshotNode.Kind != yaml.MappingNode {
			return errors.New("配置项 screenshot 必须是映射")
		}
	}

	hotkeyNode := mappingValue(screenshotNode, "hotkey")
	if hotkeyNode == nil {
		screenshotNode.Content = append(screenshotNode.Content, scalarNode("hotkey"), scalarNode(hotkey))
	} else {
		if hotkeyNode.Kind == yaml.AliasNode && hotkeyNode.Alias != nil {
			hotkeyNode = hotkeyNode.Alias
		}
		hotkeyNode.Kind = yaml.ScalarNode
		hotkeyNode.Tag = "!!str"
		hotkeyNode.Value = hotkey
	}

	var out bytes.Buffer
	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(2)
	if err := encoder.Encode(&doc); err != nil {
		_ = encoder.Close()
		return fmt.Errorf("编码配置文件失败: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return fmt.Errorf("编码配置文件失败: %w", err)
	}
	return writeConfigAtomic(path, out.Bytes(), fileMode)
}

func mappingValue(mapping *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	return nil
}

func scalarNode(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
}

func writeConfigAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".config-*.yaml.tmp")
	if err != nil {
		return fmt.Errorf("创建临时配置文件失败: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写入配置失败: %w", err)
	}
	if err := tmp.Chmod(mode); err != nil {
		// Windows does not fully support Unix permission bits; ignore chmod errors.
		_ = err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("刷新配置失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时配置失败: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("保存配置文件失败: %w", err)
	}
	cleanup = false
	return nil
}

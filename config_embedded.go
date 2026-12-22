package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"strings"

	"gopkg.in/yaml.v3"
)

// embeddedConfigYAMLBase64 is populated at build time by the ignored local file
// config.embedded.local.go (compiled with the "production" build tag). It lets
// a standalone mhxy.exe run without an external config.yaml.
var embeddedConfigYAMLBase64 string

// defaultRuntimeConfig returns the built-in config, overlaid with the embedded
// local config when present. Without an embedded config it returns the standard
// built-in defaults.
func defaultRuntimeConfig() (Config, error) {
	cfg := DefaultConfig()
	encoded := strings.TrimSpace(embeddedConfigYAMLBase64)
	if encoded == "" {
		return cfg, nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return Config{}, errors.New("解析内置配置失败：编码无效")
	}
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return Config{}, errors.New("解析内置配置失败：内容无效")
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return Config{}, errors.New("解析内置配置失败：不支持多个 YAML 文档")
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, errors.New("内置配置校验失败：" + err.Error())
	}
	return cfg, nil
}

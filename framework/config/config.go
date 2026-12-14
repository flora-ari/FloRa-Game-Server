package config

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"
)

// 加载给定路径的配置文件，并将其解码到指定的输出结构体中。
// out 定义为config struct(里面存着有效 config 的 key)；未知 key 扔掉, 在启动时捕获配置错误
func Load(path string, out any) error {
	raw, err := os.ReadFile(path)

	if err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	return Decode(raw, out)
}

// Decode 将给定的 YAML 数据解码到指定的输出结构体中。
func Decode(raw []byte, out any) error {
	expanded := ExpandEnv(string(raw))
	dec := yaml.NewDecoder(bytes.NewReader([]byte(expanded)))
	dec.KnownFields(true)

	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("failed to decode config: %w", err)
	}
	if v, ok := out.(interface{ Validate() error }); ok {
		if err := v.Validate(); err != nil {
			return fmt.Errorf("config validation failed: %w", err)
		}
	}
	return nil
}

// 用环境变量替换 yaml 配置文件中的参数
func ExpandEnv(s string) string {
	return os.Expand(s, func(key string) string {
		name, def, hasDefault := strings.Cut(key, ":-")

		if v, ok := os.LookupEnv(name); ok {
			return v
		}
		if hasDefault {
			return def
		}
		return ""
	})
}

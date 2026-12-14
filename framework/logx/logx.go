package logx

import (
	"io"
	"log/slog"
	"os"
	"strings"
)

// 用于配置 全局日志
type Config struct {
	// Level is one of debug, info, warn, error. Default: info.
	Level string `yaml:"level"`
	// Format is "json" (production, machine readable) or "text" (development). Default: text.
	Format string `yaml:"format"`
	// AddSource adds the file:line of the log call to every record.
	AddSource bool `yaml:"add_source"`
}

// 将文本级别映射到 slog.Level，未知值映射到 info
func ParseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warnning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// 根据 Config 配置新建一个新的 写日志器
func New(cfg Config, w io.Writer) *slog.Logger {
	if w == nil {
		w = os.Stdout
	}
	opts := &slog.HandlerOptions{Level: ParseLevel(cfg.Level), AddSource: cfg.AddSource}
	var h slog.Handler

	if strings.EqualFold(cfg.Format, "json") {
		h = slog.NewJSONHandler(w, opts)
	} else {
		h = slog.NewTextHandler(w, opts)
	}
	return slog.New(h)
}

// 创建一个新的 logger 并把它设置为 默认的 logger, 并返回它
func Setup(cfg Config) *slog.Logger {
	l := New(cfg, os.Stdout)
	slog.SetDefault(l)
	return l
}

// 模块返回一个带有 “module” 属性的子日志记录器
// 每个框架组件都使用它
func Module(name string) *slog.Logger {
	return slog.Default().With(slog.String("module", name))
}

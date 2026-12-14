package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// 模块是有生命周期的服务器单元
//   - 初始资源准备 （连接数据库、验证配置）。
//   - 启动开始服务 （监听套接字、订阅总线）。 不能被阻塞
//   - 停止之后释放资源。按照相反的顺序调用，并且必须遵守 tx 的停止时间
type Module interface {
	Name() string
	Init(ctx context.Context) error
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

// APP 中的可选项目
type Options struct {
	// StopTimeout 限制停在停止过程中的总时间，默认为 30s
	StopTimeout time.Duration
	// 用于生命周期消息的 logger。 默认：slog.Default()
	Logger *slog.Logger
}

// App 启动列表中的所有组件
type App struct {
	opts    Options
	modules []Module
	started []Module
}

// 创建一个新的 App
func New(opts Options) *App {
	if opts.StopTimeout <= 0 {
		opts.StopTimeout = 30 * time.Second
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	return &App{opts: opts}
}

// 加入额外模块到 App 中。被依赖的组件必须被先加入
func (a *App) Add(m ...Module) {
	a.modules = append(a.modules, m...)
}

// 初始化启动，并且启动模块；如果失败则停止已启动的模块并返回错误
// 模块被停止之后返回错误信息
func (a *App) Start(ctx context.Context) error {
	for _, m := range a.modules {
		a.opts.Logger.Info("module init", "module", m.Name())
		if err := m.Init(ctx); err != nil {
			return fmt.Errorf("init %s: %w", m.Name(), err)
		}
	}

	for _, m := range a.modules {
		a.opts.Logger.Info("module start", "module", m.Name())
		if err := m.Start(ctx); err != nil {
			stopErr := a.Stop()
			return errors.Join(fmt.Errorf("start %s: %w", m.Name(), err), stopErr)
		}
		a.modules = append(a.modules, m)
	}
	return nil
}

// 停止会按照反向顺序在 StopTimeout 内终止已启动的模块
func (a *App) Stop() error {
	ctx, cancel := context.WithTimeout(context.Background(), a.opts.StopTimeout)
	defer cancel()
	var errs []error

	for i := len(a.started) - 1; i >= 0; i-- {
		m := a.started[i]
		a.opts.Logger.Info("module stop", "module", m.Name())
		if err := m.Stop(ctx); err != nil {
			a.opts.Logger.Error("module stop failed", "module", m.Name(), "err", err)
			errs = append(errs, fmt.Errorf("stop %s: %w", m.Name(), err))
		}
	}
	a.started = nil
	return errors.Join(errs...)
}

// Run 用于启动 App, 到 ctx 被取消为止会被阻塞 或者 终止信号到达
// 然后优雅地关闭 App
func (a *App) Run(ctx context.Context) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := a.Start(ctx); err != nil {
		return err
	}
	a.opts.Logger.Info("server started")
	<-ctx.Done()
	a.opts.Logger.Info("shutdown requested")
	return a.Stop()
}

// Func 是一个快捷适配器用于初始化一个
type Func struct {
	ModuleName string
	OnInit     func(ctx context.Context) error
	OnStart    func(ctx context.Context) error
	OnStop     func(ctx context.Context) error
}

func (f Func) Name() string { return f.ModuleName }

func (f Func) Start(ctx context.Context) error {
	if f.OnStart == nil {
		return nil
	}
	return f.OnStart(ctx)
}

func (f Func) Init(ctx context.Context) error {
	if f.OnInit == nil {
		return nil
	}
	return f.OnInit(ctx)
}

func (f Func) Stop(ctx context.Context) error {
	if f.OnStop == nil {
		return nil
	}
	return f.OnStop(ctx)
}

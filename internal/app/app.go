// Package app 是 CLI 与后续 HTTP 接口共用的应用服务层。
//
// 本包负责组装配置、日志与命令运行依赖，命令处理函数只做参数解析与结果输出。
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime"

	"github.com/lingting/agentflow/internal/config"
	"github.com/lingting/agentflow/internal/logging"
	"github.com/lingting/agentflow/internal/release"
	"github.com/lingting/agentflow/internal/storage"
)

// BuildInfo 是通过构建变量注入的版本信息。
type BuildInfo struct {
	Version   string
	Commit    string
	BuildDate string
}

// String 返回多行版本信息，供 --version 与 version 子命令共用。
func (b BuildInfo) String() string {
	return fmt.Sprintf(
		"agentflow %s\n提交: %s\n构建时间: %s\nGo: %s\n平台: %s\n",
		b.Version,
		b.Commit,
		b.BuildDate,
		runtime.Version(),
		runtime.GOOS+"/"+runtime.GOARCH,
	)
}

// IsRelease 报告当前是否为正式发布构建。
//
// 判定沿用发布流程的版本号规则：只有注入 vMAJOR.MINOR.PATCH 才是正式制品，缺省构建变量
// 与本地 `make build` 都属于本地开发构建。
func (b BuildInfo) IsRelease() bool {
	return release.IsReleaseVersion(b.Version)
}

// Options 是构造应用实例所需的运行期选项。
type Options struct {
	// Build 是版本信息。
	Build BuildInfo
	// Stdout 用于普通命令输出，默认 os.Stdout。
	Stdout io.Writer
	// Stderr 用于日志与错误输出，默认 os.Stderr。
	Stderr io.Writer
}

// App 持有一次进程运行所需的共享依赖。
type App struct {
	build  BuildInfo
	stdout io.Writer
	stderr io.Writer
	logger *logging.Logger
}

// New 构造应用实例，并创建输出到标准错误流的日志器。
func New(options Options) (*App, error) {
	stdout := options.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := options.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	logger, err := logging.New(stderr, logging.DefaultLevel)
	if err != nil {
		return nil, err
	}
	return &App{
		build:  options.Build,
		stdout: stdout,
		stderr: stderr,
		logger: logger,
	}, nil
}

// Build 返回构建版本信息。
func (a *App) Build() BuildInfo {
	return a.build
}

// Stdout 返回普通输出写入器。
func (a *App) Stdout() io.Writer {
	return a.stdout
}

// Stderr 返回错误输出写入器。
func (a *App) Stderr() io.Writer {
	return a.stderr
}

// Logger 返回应用日志器。
func (a *App) Logger() *logging.Logger {
	return a.logger
}

// LoadConfig 从数据库配置表加载生效配置，并打开数据库返回存储入口。
//
// 顺序固定：解析数据目录 → 打开数据库（迁移随之执行）→ 读配置表 → 缺项用内置默认值补齐并
// 落库 → 按构建类型补齐端口 → 应用日志级别。数据目录与数据库路径由参数决定，不来自配置表：
// 配置表本身就在数据库里，无法再决定数据库位置。
//
// 调用方负责关闭返回的存储入口；失败时不返回任何资源，也不打印错误（错误由命令层统一输出）。
func (a *App) LoadConfig(ctx context.Context, dataDir string) (*config.Config, storage.Store, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	resolved, err := config.DataDir(dataDir)
	if err != nil {
		return nil, nil, err
	}
	store, err := a.OpenStore(ctx, config.DatabasePath(resolved))
	if err != nil {
		return nil, nil, err
	}
	cfg, err := a.loadStoredConfig(ctx, store, resolved)
	if err != nil {
		return nil, nil, errors.Join(err, store.Close())
	}
	applied, err := a.applyConfig(ctx, cfg)
	if err != nil {
		return nil, nil, errors.Join(err, store.Close())
	}
	return applied, store, nil
}

// LoadServerConfig 读取配置表并返回生效配置，但不把存储入口交给调用方。
//
// 它用于"只需要知道配置值"的命令（例如取服务地址、计算后台日志路径）：内部临时打开数据库
// 读出配置后立即关闭，服务端自己的生命周期仍由 internal/server 管理。
func (a *App) LoadServerConfig(ctx context.Context, dataDir string) (*config.Config, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	resolved, err := config.DataDir(dataDir)
	if err != nil {
		return nil, err
	}
	store, err := a.OpenStore(ctx, config.DatabasePath(resolved))
	if err != nil {
		return nil, err
	}
	cfg, err := a.loadStoredConfig(ctx, store, resolved)
	if closeErr := store.Close(); closeErr != nil && err == nil {
		err = fmt.Errorf("关闭数据库失败: %w", closeErr)
	}
	if err != nil {
		return nil, err
	}
	return a.applyConfig(ctx, cfg)
}

// LoadStartupConfig 只解析启动定位参数并返回内置默认配置。
//
// 服务端使用它作为启动装载：数据目录与数据库路径必须在打开数据库之前确定，而真实配置项存在
// 数据库里。因此这里不打开数据库——迁移与配置表读取都在取得服务端进程锁之后进行，避免在
// 没有锁的情况下让两个进程同时执行迁移。
func (a *App) LoadStartupConfig(ctx context.Context, dataDir string) (*config.Config, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	resolved, err := config.DataDir(dataDir)
	if err != nil {
		return nil, err
	}
	cfg := config.Default(resolved)
	if validateErr := cfg.Validate(); validateErr != nil {
		return nil, validateErr
	}
	return cfg, nil
}

// loadStoredConfig 读取配置表并返回生效配置。
//
// 表为空时用内置默认值构造并落库：空库首次启动因此与原先的默认行为一致。配置内容损坏时
// 返回错误，不静默退回默认值——否则用户会以为自己的配置生效了。
func (a *App) loadStoredConfig(
	ctx context.Context,
	store storage.Store,
	dataDir string,
) (*config.Config, error) {
	stored, err := store.GetAppConfig(ctx)
	switch {
	case errors.Is(err, storage.ErrNotFound):
		cfg := config.Default(dataDir)
		if validateErr := cfg.Validate(); validateErr != nil {
			return nil, validateErr
		}
		encoded, encodeErr := config.Encode(cfg)
		if encodeErr != nil {
			return nil, encodeErr
		}
		if _, saveErr := store.SaveAppConfig(ctx, storage.AppConfig{Config: encoded}); saveErr != nil {
			return nil, saveErr
		}
		a.logger.Slog().DebugContext(ctx, "已写入内置默认运行配置")
		return cfg, nil
	case err != nil:
		return nil, err
	}
	cfg, err := config.Load(stored.Config, dataDir)
	if err != nil {
		return nil, err
	}
	a.logger.Slog().DebugContext(ctx, "已读取数据库运行配置", slog.String("updated_at", stored.UpdatedAt.String()))
	return cfg, nil
}

// applyConfig 补齐与构建类型相关的默认值并调整日志级别。
func (a *App) applyConfig(ctx context.Context, cfg *config.Config) (*config.Config, error) {
	// 未配置监听端口时按构建类型落为默认端口：本地开发构建与正式发布制品使用不同端口，
	// 同一台机器上并发运行两者时不会争用同一端口。
	if cfg.Server.Port <= 0 {
		cfg.Server.Port = config.ServerPortFor(a.build.IsRelease())
	}
	if err := a.logger.SetLevel(cfg.App.LogLevel); err != nil {
		return nil, fmt.Errorf("应用日志级别失败: %w", err)
	}
	a.logger.Slog().DebugContext(
		ctx,
		"配置已加载",
		slog.String("data_dir", cfg.DataDir),
		slog.String("database_path", cfg.Storage.DatabasePath),
		slog.String("log_level", a.logger.Level()),
	)
	return cfg, nil
}

package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/lingting/agentflow/internal/storage"
	"github.com/lingting/agentflow/internal/storage/sqlite"
)

// OpenStore 按数据库文件路径打开数据库并返回存储入口。
//
// 路径由数据目录派生（见 config.DatabasePath），不来自配置表：配置表本身就在数据库里。
// 打开过程会自动创建父目录并确认或初始化 Schema；调用方负责在结束后调用 Close。
func (a *App) OpenStore(ctx context.Context, databasePath string) (storage.Store, error) {
	path := strings.TrimSpace(databasePath)
	if path == "" {
		return nil, fmt.Errorf("打开数据库失败: 数据库路径为空")
	}
	db, err := sqlite.Open(ctx, sqlite.Options{Path: path})
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	a.logger.Slog().DebugContext(ctx, "数据库已打开", "path", db.Path())
	return db, nil
}

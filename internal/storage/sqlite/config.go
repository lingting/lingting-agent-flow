package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/lingting/agentflow/internal/storage"
)

// appConfigID 是配置表唯一一行的主键。
//
// 表结构的 CHECK 只允许这一个取值：配置是一份整体事实，不按行拆分。
const appConfigID = "default"

// configStore 实现 storage.ConfigStore。
type configStore struct {
	q queryer
}

// GetAppConfig 读取唯一一行配置。
//
// 表中没有记录时返回 storage.ErrNotFound，由应用层决定用内置默认值补齐后写回；配置内容
// 解析失败属于数据损坏，按错误返回而不是退回默认值——静默回落会让用户以为配置生效了。
func (s configStore) GetAppConfig(ctx context.Context) (*storage.AppConfig, error) {
	const statement = `
SELECT config_json, created_at, updated_at FROM app_config WHERE id = ?`
	var (
		raw       string
		createdAt int64
		updatedAt int64
	)
	err := s.q.QueryRowContext(ctx, statement, appConfigID).Scan(&raw, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, storage.ErrNotFound
	}
	if err != nil {
		return nil, wrapError("查询运行配置", err)
	}
	if !json.Valid([]byte(raw)) {
		return nil, fmt.Errorf("查询运行配置: 配置内容不是合法 JSON")
	}
	return &storage.AppConfig{
		Config:    json.RawMessage(raw),
		CreatedAt: fromMillis(createdAt),
		UpdatedAt: fromMillis(updatedAt),
	}, nil
}

// SaveAppConfig 写入或覆盖唯一一行配置，返回写入后的记录。
//
// 覆盖保留原始 created_at：配置只有一行，创建时间表达"这份配置从何时开始存在"，每次
// 写入都刷新它会让该字段失去意义。
func (s configStore) SaveAppConfig(
	ctx context.Context,
	config storage.AppConfig,
) (*storage.AppConfig, error) {
	if len(config.Config) == 0 {
		return nil, fmt.Errorf("保存运行配置: 配置内容不能为空")
	}
	if !json.Valid(config.Config) {
		return nil, fmt.Errorf("保存运行配置: 配置内容不是合法 JSON")
	}
	now := nowMillis()
	const statement = `
INSERT INTO app_config (id, config_json, created_at, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET config_json = excluded.config_json, updated_at = excluded.updated_at`
	if _, err := s.q.ExecContext(
		ctx,
		statement,
		appConfigID,
		string(config.Config),
		now,
		now,
	); err != nil {
		return nil, wrapError("保存运行配置", err)
	}
	return s.GetAppConfig(ctx)
}

package httpapi

import (
	"log/slog"
)

// Handlers 是按资源聚合的类型化 Handler 集合。
//
// 生成的路由注册代码显式接收该聚合：既不使用 init()，也不使用 blank import 收集，
// 装配点只有 internal/httpserver 一处。
type Handlers struct {
	// Role 处理角色只读接口。
	Role *RoleHandler
	// EventStream 处理任务事件的只读实时流。
	EventStream *EventStreamHandler
	// Health 处理健康检查。
	//
	// 整体状态为 ok 时 200，否则 503：两种状态的载荷相同。
	Health *HealthHandler
	// SystemInfo 处理构建信息只读查询。
	SystemInfo *SystemInfoHandler
	// Settings 处理基础运行配置只读查询。
	Settings *SettingsHandler
	// Overview 处理概览汇总的四条只读计数接口。
	Overview *OverviewHandler
	// History 处理事件时间线只读查询。
	History *HistoryHandler
	// ExecutionRecord 处理执行记录的只读查询。
	ExecutionRecord *ExecutionRecordHandler
}

// NewHandlers 构造类型化 Handler 集合。
//
// 依赖缺失时仍然返回处理器：请求会由路由运行时的前置检查给出 503，而不是 404 或
// 伪造的空结果。
func NewHandlers(deps Deps) Handlers {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return Handlers{
		Role:            newRoleHandler(deps.Roles, logger),
		EventStream:     &EventStreamHandler{history: deps.History},
		Health:          &HealthHandler{health: deps.Health},
		SystemInfo:      &SystemInfoHandler{systemInfo: deps.SystemInfo},
		Settings:        &SettingsHandler{config: deps.RuntimeConfig},
		Overview:        &OverviewHandler{overview: deps.Overview},
		History:         &HistoryHandler{history: deps.History},
		ExecutionRecord: &ExecutionRecordHandler{records: deps.ExecutionRecords},
	}
}

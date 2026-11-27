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
		Role:        newRoleHandler(deps.Roles, logger),
		EventStream: &EventStreamHandler{history: deps.History},
	}
}

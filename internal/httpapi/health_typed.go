package httpapi

import (
	"context"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// 运行时只读信息接口路径。
const (
	// PathHealth 是健康检查路径。
	PathHealth = APIPrefix + "/health"
	// PathSystemInfo 是系统信息路径。
	PathSystemInfo = APIPrefix + "/system/info"
)

// HealthHandler 提供健康检查的类型化只读接口。
//
// 它只读取进程内已有的检查能力：探测存储可达性，不建立 SSH / Docker 会话，也不改变
// 任何持久化状态。
type HealthHandler struct {
	// health 为空时该路径任何方法都先返回 503。
	health *app.HealthService
}

// Check 处理健康检查。
//
// @api GET PathHealth
//
// 整体状态为 ok 时返回 200，否则返回 503：两种状态的响应体相同，都是真实的逐项检查
// 结果。依赖缺失与检查结果为 degraded 是两件事，后者不由 Availability 表达。
func (h *HealthHandler) Check(ctx context.Context) (apikit.Probe[app.Health], error) {
	health := h.health.Check(ctx)
	if health.Status != app.HealthStatusOK {
		return apikit.ProbeUnavailable(health), nil
	}
	return apikit.ProbeOK(health), nil
}

// Availability 报告健康检查接口的依赖可用性。
//
// 依赖缺失时该路径上任何方法都先返回 503，且文案由 Handler 自己给出。
func (h *HealthHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.health != nil,
		Message:   "健康检查服务未初始化",
	}
}

// SystemInfoHandler 提供构建信息只读接口。
//
// 它只输出构建期确定的字段：版本、提交号、构建时间、Go 版本与平台，不含路径与凭据。
type SystemInfoHandler struct {
	// systemInfo 为空时该路径任何方法都先返回 503。
	systemInfo func() app.SystemInfo
}

// Get 处理系统信息查询。
//
// @api GET PathSystemInfo
func (h *SystemInfoHandler) Get(ctx context.Context) (apikit.Success[app.SystemInfo], error) {
	return apikit.NewSuccess(h.systemInfo()), nil
}

// Availability 报告系统信息接口的依赖可用性。
func (h *SystemInfoHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.systemInfo != nil,
		Message:   "系统信息服务未初始化",
	}
}

// SettingsHandler 提供基础运行配置只读接口。
//
// 快照由服务启动阶段生成：配置已从数据库配置表读出并完成命令行覆盖，监听地址是最终生效值。
// 请求期间不重新读取配置表，也不触发磁盘扫描、远程连接或配置重载；修改配置需要重启服务。
type SettingsHandler struct {
	// config 为空时该路径任何方法都先返回 503。
	config *app.RuntimeConfig
}

// Get 处理基础运行配置查询。
//
// @api GET PathSettingsConfig
//
// 快照缺失时返回 503，不返回伪造的默认配置。
func (h *SettingsHandler) Get(ctx context.Context) (apikit.Success[app.RuntimeConfig], error) {
	return apikit.NewSuccess(*h.config), nil
}

// Availability 报告基础运行配置接口的依赖可用性。
func (h *SettingsHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.config != nil,
		Message:   "基础运行配置快照未初始化",
	}
}

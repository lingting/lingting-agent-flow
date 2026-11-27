package httpapi

import (
	"context"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// OverviewHandler 提供概览汇总的类型化只读计数接口。
//
// 它只做协议转换：计数全部由 app.OverviewService 从持久化事实读出，HTTP 层不补 0、
// 不推导执行结论，也不缓存结果。
type OverviewHandler struct {
	// overview 为空时这些路径任何方法都先返回 503。
	overview *app.OverviewService
}

// Requirements 处理需求状态计数。
//
// @api GET PathOverviewRequirements
func (h *OverviewHandler) Requirements(
	ctx context.Context,
) (apikit.Success[OverviewStatusCountsResponse], error) {
	counts, err := h.overview.RequirementStatusCounts(ctx)
	if err != nil {
		return apikit.Success[OverviewStatusCountsResponse]{}, err
	}
	return apikit.NewSuccess(statusCountsResponse(counts)), nil
}

// Projects 处理项目配置维度计数。
//
// @api GET PathOverviewProjects
func (h *OverviewHandler) Projects(
	ctx context.Context,
) (apikit.Success[OverviewProjectCountsResponse], error) {
	counts, err := h.overview.ProjectCounts(ctx)
	if err != nil {
		return apikit.Success[OverviewProjectCountsResponse]{}, err
	}
	return apikit.NewSuccess(OverviewProjectCountsResponse{
		Total:           counts.Total,
		WithDefaultHost: counts.WithDefaultHost,
		WithCaches:      counts.WithCaches,
	}), nil
}

// Tasks 处理任务状态计数。
//
// @api GET PathOverviewTasks
func (h *OverviewHandler) Tasks(
	ctx context.Context,
) (apikit.Success[OverviewStatusCountsResponse], error) {
	counts, err := h.overview.TaskStatusCounts(ctx)
	if err != nil {
		return apikit.Success[OverviewStatusCountsResponse]{}, err
	}
	return apikit.NewSuccess(statusCountsResponse(counts)), nil
}

// Hosts 处理执行节点校验状态计数。
//
// @api GET PathOverviewHosts
func (h *OverviewHandler) Hosts(
	ctx context.Context,
) (apikit.Success[OverviewStatusCountsResponse], error) {
	counts, err := h.overview.HostValidationStatusCounts(ctx)
	if err != nil {
		return apikit.Success[OverviewStatusCountsResponse]{}, err
	}
	return apikit.NewSuccess(statusCountsResponse(counts)), nil
}

// Availability 报告概览汇总接口的依赖可用性。
//
// 依赖缺失时这四条路径上任何方法都先返回 503，且文案由 Handler 自己给出。
func (h *OverviewHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.overview != nil,
		Message:   "概览汇总服务未初始化",
	}
}

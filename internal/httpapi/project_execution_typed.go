package httpapi

import (
	"context"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// 项目执行与需求进度路径。
const (
	// PathProjectStart 是开始项目执行路径。
	PathProjectStart = PathProject + "/" + projectStartSegment
	// PathProjectCancel 是请求停止项目执行路径。
	PathProjectCancel = PathProject + "/" + projectCancelSegment
	// PathProjectExecution 是项目执行状态路径。
	PathProjectExecution = PathProject + "/" + projectExecutionSegment
	// PathProjectTasks 是项目正式任务列表路径。
	PathProjectTasks = PathProject + "/" + projectTasksSegment
	// PathRequirementProgress 是需求进度路径。
	PathRequirementProgress = PathRequirement + "/" + requirementProgressSegment
)

// ProjectExecutionHandler 提供项目执行动作与只读投影接口。
//
// 它只做协议转换：执行权、项目内顺序与进度聚合全部由 domain 与 app 决定。请求不接受
// 任务状态、租约 owner、epoch、执行结果或任务顺序，也不提供"提前启动某个后续任务"的入口。
type ProjectExecutionHandler struct {
	// execution 为空时这些路径任何方法都先返回 503。
	execution *app.ProjectExecutionService
}

// Start 处理开始项目执行。
//
// @api POST PathProjectStart
//
// 开始只取得项目执行权并触发一次调度扫描，不直接执行任务：任务状态、执行权与执行结果
// 全部由服务端依据持久化事实计算。
func (h *ProjectExecutionHandler) Start(
	ctx context.Context,
	projectID apikit.Path[string],
) (apikit.Success[ProjectExecutionResponse], error) {
	result, err := h.execution.Start(ctx, projectID.Value())
	if err != nil {
		return apikit.Success[ProjectExecutionResponse]{}, err
	}
	return apikit.NewSuccess(projectExecutionResponse(result)), nil
}

// Cancel 处理请求停止项目执行。
//
// @api POST PathProjectCancel
//
// 停止只记录停止请求，不等待在途任务立即结束：真实收敛由任务取消入口完成。
func (h *ProjectExecutionHandler) Cancel(
	ctx context.Context,
	projectID apikit.Path[string],
) (apikit.Success[ProjectExecutionResponse], error) {
	result, err := h.execution.Cancel(ctx, projectID.Value())
	if err != nil {
		return apikit.Success[ProjectExecutionResponse]{}, err
	}
	return apikit.NewSuccess(projectExecutionResponse(result)), nil
}

// ExecutionStatus 处理项目执行状态查询。
//
// @api GET PathProjectExecution
//
// 只读：查询不触发启动、续租、释放或任何其他写操作。
func (h *ProjectExecutionHandler) ExecutionStatus(
	ctx context.Context,
	projectID apikit.Path[string],
) (apikit.Success[ProjectExecutionResponse], error) {
	result, err := h.execution.Execution(ctx, projectID.Value())
	if err != nil {
		return apikit.Success[ProjectExecutionResponse]{}, err
	}
	return apikit.NewSuccess(projectExecutionResponse(result)), nil
}

// Tasks 处理项目正式任务列表查询。
//
// @api GET PathProjectTasks
//
// 只读：列表顺序由服务端的项目内排序规则固定，不接受客户端排序参数。
func (h *ProjectExecutionHandler) Tasks(
	ctx context.Context,
	projectID apikit.Path[string],
) (apikit.Success[ProjectTaskListResponse], error) {
	views, err := h.execution.ListTasks(ctx, projectID.Value())
	if err != nil {
		return apikit.Success[ProjectTaskListResponse]{}, err
	}
	return apikit.NewSuccess(ProjectTaskListResponse{
		Records: projectTaskResponses(views),
		Total:   len(views),
	}), nil
}

// Availability 报告项目执行接口的依赖可用性。
func (h *ProjectExecutionHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.execution != nil,
		Message:   "项目执行服务未初始化",
	}
}

// RequirementProgressHandler 提供需求进度的只读查询接口。
//
// 它单独成一个 Handler：进度依赖需求查询能力，而不是项目执行能力，缺失时的 503 文案
// 与依赖集合都不同。
type RequirementProgressHandler struct {
	// requirements 为空时该路径任何方法都先返回 503。
	requirements *app.RequirementService
}

// Progress 处理需求进度查询。
//
// @api GET PathRequirementProgress
//
// 只读：进度只来源于持久化的任务状态，不使用时间戳或模型输出推断。
func (h *RequirementProgressHandler) Progress(
	ctx context.Context,
	requirementID apikit.Path[string],
) (apikit.Success[RequirementProgressResponse], error) {
	progress, err := h.requirements.Progress(ctx, requirementID.Value())
	if err != nil {
		return apikit.Success[RequirementProgressResponse]{}, err
	}
	return apikit.NewSuccess(requirementProgressResponse(progress)), nil
}

// Availability 报告需求进度接口的依赖可用性。
func (h *RequirementProgressHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.requirements != nil,
		Message:   "需求服务未初始化",
	}
}

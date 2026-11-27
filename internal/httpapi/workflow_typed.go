package httpapi

import (
	"context"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// 任务级工作流路径。
const (
	// PathTaskPlan 是计划生成路径。
	PathTaskPlan = PathTask + "/" + planSegment
	// PathTaskExecuteWorkflow 是启动编排路径。
	PathTaskExecuteWorkflow = PathTask + "/" + executeWorkflowSegment
	// PathTaskCancelWorkflow 是取消编排路径。
	PathTaskCancelWorkflow = PathTask + "/" + cancelWorkflowSegment
	// PathTaskResumeWorkflow 是恢复编排路径。
	PathTaskResumeWorkflow = PathTask + "/" + resumeWorkflowSegment
	// PathTaskWorkflow 是编排状态查询路径。
	PathTaskWorkflow = PathTask + "/" + workflowSegment
)

// WorkflowHandler 提供任务级工作流与计划生成的类型化接口。
//
// 它只做协议转换：任务能否开始、计划是否写入、执行权归谁全部由 app 与 domain 决定。
type WorkflowHandler struct {
	// workflow 为空时这些路径任何方法都先返回 503。
	workflow *app.TaskWorkflowService
}

// Plan 处理计划生成。
//
// @api POST PathTaskPlan
//
// 该入口是同步的：只有计划写入数据库或失败收敛完成后才写出响应。失败结果仍包含可用的
// 诊断信息（会话、阶段、真实任务状态），但接口必须以错误响应结束：未写入计划时返回 200
// 会让调用方误以为计划已就绪。
func (h *WorkflowHandler) Plan(
	ctx context.Context,
	taskID apikit.Path[string],
	body apikit.OptionalBody[PlanRequest],
) (apikit.Success[PlanResponse], error) {
	request, err := body.Value().toGeneratePlanRequest(taskID.Value())
	if err != nil {
		return apikit.Success[PlanResponse]{}, err
	}
	result, err := h.workflow.GeneratePlan(ctx, request)
	if err != nil {
		return apikit.Success[PlanResponse]{}, err
	}
	return apikit.NewSuccess(planResponse(result)), nil
}

// Start 处理一次任务级编排启动。
//
// @api POST PathTaskExecuteWorkflow
//
// 该入口立即返回执行记录的真实初始状态（202）：编排在受生命周期管理的后台推进。
func (h *WorkflowHandler) Start(
	ctx context.Context,
	taskID apikit.Path[string],
	body apikit.OptionalBody[StartWorkflowRequest],
) (apikit.Accepted[WorkflowRunResponse], error) {
	request, err := body.Value().toStartRequest(taskID.Value())
	if err != nil {
		return apikit.Accepted[WorkflowRunResponse]{}, err
	}
	result, err := h.workflow.StartWorkflow(ctx, request)
	if err != nil {
		return apikit.Accepted[WorkflowRunResponse]{}, err
	}
	return apikit.NewAccepted(workflowRunResponse(result)), nil
}

// Cancel 处理取消在途编排。
//
// @api POST PathTaskCancelWorkflow
func (h *WorkflowHandler) Cancel(
	ctx context.Context,
	taskID apikit.Path[string],
) (apikit.Success[WorkflowRunResponse], error) {
	result, err := h.workflow.CancelWorkflow(ctx, taskID.Value())
	if err != nil {
		return apikit.Success[WorkflowRunResponse]{}, err
	}
	return apikit.NewSuccess(workflowRunResponse(result)), nil
}

// Resume 处理从已确认进度恢复编排。
//
// @api POST PathTaskResumeWorkflow
func (h *WorkflowHandler) Resume(
	ctx context.Context,
	taskID apikit.Path[string],
	body apikit.OptionalBody[ResumeWorkflowRequest],
) (apikit.Accepted[WorkflowRunResponse], error) {
	request, err := body.Value().toResumeRequest(taskID.Value())
	if err != nil {
		return apikit.Accepted[WorkflowRunResponse]{}, err
	}
	result, err := h.workflow.ResumeWorkflow(ctx, request)
	if err != nil {
		return apikit.Accepted[WorkflowRunResponse]{}, err
	}
	return apikit.NewAccepted(workflowRunResponse(result)), nil
}

// Status 处理编排状态查询。
//
// @api GET PathTaskWorkflow
func (h *WorkflowHandler) Status(
	ctx context.Context,
	taskID apikit.Path[string],
) (apikit.Success[WorkflowStatusResponse], error) {
	result, err := h.workflow.GetWorkflowStatus(ctx, taskID.Value())
	if err != nil {
		return apikit.Success[WorkflowStatusResponse]{}, err
	}
	return apikit.NewSuccess(workflowStatusResponse(result)), nil
}

// Availability 报告工作流编排接口的依赖可用性。
func (h *WorkflowHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.workflow != nil,
		Message:   "工作流编排服务未初始化",
	}
}

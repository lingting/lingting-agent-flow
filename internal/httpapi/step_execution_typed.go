package httpapi

import (
	"context"
	"strings"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/domain"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// 步骤执行路径。
const (
	// PathTaskStepExecute 是单步骤执行路径。
	PathTaskStepExecute = PathTaskSteps + "/" + matchStepID + "/" + executeSegment
	// PathTaskExecuteSteps 是顺序执行路径。
	PathTaskExecuteSteps = PathTask + "/" + executeStepsSegment
)

// StepExecutionHandler 提供步骤执行的类型化接口。
//
// 该入口是同步的：只有真实调用结束、尝试进入终态后才写出响应。执行本身已经由服务层
// 持久化，因此即使响应写入失败，执行记录与状态也不会丢失。
type StepExecutionHandler struct {
	// executor 为空时这些路径任何方法都先返回 503。
	executor *app.StepExecutor
}

// Execute 处理单个步骤执行。
//
// @api POST PathTaskStepExecute
//
// 执行事实与持久化完整性分开报告：写入失败与"执行结论不是成功"都由受限执行结论错误
// 表达，不会返回 200。
func (h *StepExecutionHandler) Execute(
	ctx context.Context,
	taskID apikit.Path[string],
	stepID apikit.Path[string],
	body apikit.OptionalBody[ExecuteStepRequest],
) (apikit.Success[ExecuteStepResponse], error) {
	request, err := body.Value().toAppRequest(taskID.Value(), stepID.Value())
	if err != nil {
		return apikit.Success[ExecuteStepResponse]{}, err
	}
	result, err := h.executor.Execute(ctx, request)
	if err != nil {
		return apikit.Success[ExecuteStepResponse]{}, err
	}
	if !result.Finalized {
		message := "执行已结束，但最终状态未能完整写入"
		if len(result.FinalizationErrors) > 0 {
			message += ": " + strings.Join(result.FinalizationErrors, "；")
		}
		return apikit.Success[ExecuteStepResponse]{}, apikit.NotPersisted(message, nil)
	}
	if result.Outcome != domain.StepExecutionCompleted {
		return apikit.Success[ExecuteStepResponse]{}, apikit.Failed(executionFailureMessage(result), nil)
	}
	return apikit.NewSuccess(executeStepResponse(result)), nil
}

// ExecuteSteps 处理按顺序执行开发步骤。
//
// @api POST PathTaskExecuteSteps
func (h *StepExecutionHandler) ExecuteSteps(
	ctx context.Context,
	taskID apikit.Path[string],
	body apikit.OptionalBody[ExecuteStepsRequest],
) (apikit.Success[ExecuteStepsResponse], error) {
	request, err := body.Value().toAppRequest(taskID.Value())
	if err != nil {
		return apikit.Success[ExecuteStepsResponse]{}, err
	}
	result, err := h.executor.ExecuteSteps(ctx, request)
	if err != nil {
		return apikit.Success[ExecuteStepsResponse]{}, err
	}
	return apikit.NewSuccess(executeStepsResponse(result)), nil
}

// Availability 报告步骤执行接口的依赖可用性。
func (h *StepExecutionHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.executor != nil,
		Message:   "步骤执行服务未初始化",
	}
}

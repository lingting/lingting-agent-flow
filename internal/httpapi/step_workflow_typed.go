package httpapi

import (
	"context"
	"errors"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// 步骤开发—验证闭环路径。
const (
	// PathTaskStepExecuteAndValidate 是开发—验证闭环路径。
	PathTaskStepExecuteAndValidate = PathTaskSteps + "/" + matchStepID + "/" + executeAndValidateSegment
	// PathTaskStepOpenRepairCycle 是显式开启执行周期路径。
	PathTaskStepOpenRepairCycle = PathTaskSteps + "/" + matchStepID + "/" + openRepairCycleSegment
	// PathTaskStepRepairCycleEligibility 是执行周期资格查询路径。
	PathTaskStepRepairCycleEligibility = PathTaskSteps + "/" + matchStepID + "/" + repairCycleEligibilitySegment
)

// StepWorkflowHandler 提供单步骤开发—验证闭环的类型化接口。
//
// 该入口是同步的：只有开发与验证都收敛并完成收口写入后才写出 200。执行与验证本身已经
// 由服务层持久化，因此即使响应写入失败，执行记录与验证记录也不会丢失。
type StepWorkflowHandler struct {
	// workflow 为空时这些路径任何方法都先返回 503。
	workflow *app.StepWorkflowService
}

// ExecuteAndValidate 处理开发后接确定性验证并按规则收口。
//
// @api POST PathTaskStepExecuteAndValidate
//
// 失败响应同样携带已经产生的执行事实：调用方不必只凭一条错误消息猜测执行细节。附加
// 字段不改变失败语义——HTTP 状态码与错误代码仍是权威结论，验证未通过的步骤永远返回 500。
func (h *StepWorkflowHandler) ExecuteAndValidate(
	ctx context.Context,
	taskID apikit.Path[string],
	stepID apikit.Path[string],
	body apikit.OptionalBody[ExecuteAndValidateStepRequest],
) (apikit.Success[ExecuteAndValidateStepResponse], error) {
	request, err := body.Value().toAppRequest(taskID.Value(), stepID.Value())
	if err != nil {
		return apikit.Success[ExecuteAndValidateStepResponse]{}, err
	}
	result, err := h.workflow.ExecuteAndValidate(ctx, request)
	if err != nil {
		return apikit.Success[ExecuteAndValidateStepResponse]{}, workflowFailure(result, err)
	}
	operationResult := workflowOperationResult(result)
	switch {
	case result.ValidationRan && !result.ValidationPersisted:
		// 验证结论没能可靠保存时不能返回成功。
		return apikit.Success[ExecuteAndValidateStepResponse]{}, apikit.NotPersisted(
			workflowNotPersistedMessage(result),
			operationResult,
		)
	case !result.Verified:
		// 未验证通过的步骤不是成功响应：调用方必须看到真实状态与原因。
		return apikit.Success[ExecuteAndValidateStepResponse]{}, apikit.Failed(
			workflowFailureMessage(result),
			operationResult,
		)
	}
	return apikit.NewSuccess(executeAndValidateResponse(result)), nil
}

// OpenRepairCycle 处理显式开启新的执行周期。
//
// @api POST PathTaskStepOpenRepairCycle
//
// 该入口只登记预算作用域，不启动任何 Agent 调用：开启成功后仍需通过 execute-and-validate
// 执行。这样"重置预算"与"执行"是两个可审计的独立动作。
func (h *StepWorkflowHandler) OpenRepairCycle(
	ctx context.Context,
	taskID apikit.Path[string],
	stepID apikit.Path[string],
) (apikit.Success[OpenRepairCycleResponse], error) {
	result, err := h.workflow.OpenRepairCycle(ctx, app.OpenRepairCycleRequest{
		TaskID: taskID.Value(),
		StepID: stepID.Value(),
	})
	if err != nil {
		return apikit.Success[OpenRepairCycleResponse]{}, err
	}
	return apikit.NewSuccess(OpenRepairCycleResponse{
		TaskID:           result.TaskID.String(),
		StepID:           result.StepID.String(),
		CycleID:          result.CycleID.String(),
		CycleSequence:    result.CycleSequence,
		MaxAttempts:      result.MaxAttempts,
		PreviousConsumed: result.PreviousConsumed,
		OpenedAt:         result.OpenedAt,
	}), nil
}

// RepairCycleEligibility 处理"能否开启新的执行周期"的只读查询。
//
// @api GET PathTaskStepRepairCycleEligibility
//
// 只读：不登记周期、不结束周期、不写事件、不改任务或步骤状态、不取任务执行权、
// 不启动 Agent，也不产生任何远程副作用。
func (h *StepWorkflowHandler) RepairCycleEligibility(
	ctx context.Context,
	taskID apikit.Path[string],
	stepID apikit.Path[string],
) (apikit.Success[RepairCycleEligibilityResponse], error) {
	result, err := h.workflow.RepairCycleEligibility(ctx, app.RepairCycleEligibilityRequest{
		TaskID: taskID.Value(),
		StepID: stepID.Value(),
	})
	if err != nil {
		// 读取失败与内部异常走统一错误映射：资格未知不能被读成"不允许开启"。
		return apikit.Success[RepairCycleEligibilityResponse]{}, err
	}
	blocking := make([]string, 0, len(result.Blocking))
	for _, blocker := range result.Blocking {
		blocking = append(blocking, string(blocker))
	}
	return apikit.NewSuccess(RepairCycleEligibilityResponse{
		TaskID:            result.TaskID.String(),
		StepID:            result.StepID.String(),
		TaskStatus:        string(result.TaskStatus),
		StepStatus:        string(result.StepStatus),
		CanOpenCycle:      result.CanOpenCycle,
		Blocking:          blocking,
		Summary:           result.Summary,
		ActiveCycle:       result.ActiveCycle,
		CycleSequence:     result.CycleSequence,
		MaxAttempts:       result.MaxAttempts,
		ConsumedAttempts:  result.ConsumedAttempts,
		RemainingAttempts: result.RemainingAttempts,
		Attempts:          result.Attempts,
	}), nil
}

// Availability 报告步骤开发—验证闭环接口的依赖可用性。
func (h *StepWorkflowHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.workflow != nil,
		Message:   "步骤开发—验证闭环服务未初始化",
	}
}

// workflowFailure 把闭环协调器的错误转换为携带执行事实的失败。
//
// 映射仍由全局错误表决定：命中规则时载荷随响应写出，未命中（内部错误）时载荷被丢弃，
// 内部错误既不附带执行事实也不暴露原文——与迁移前的判定一致。
func workflowFailure(result app.ExecuteAndValidateResult, err error) error {
	if errors.Is(err, app.ErrValidationNotPersisted) {
		// 验证结论没能落库时用同一句可读说明，并如实标注"未能完整写入"。
		return apikit.NotPersisted(workflowNotPersistedMessage(result), workflowOperationResult(result))
	}
	return apikit.Fail(err, workflowOperationResult(result))
}

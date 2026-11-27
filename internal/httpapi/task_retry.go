package httpapi

import (
	"time"

	"github.com/lingting/agentflow/internal/app"
)

// 任务显式重试接口使用的路径段。
const (
	// retrySegment 是显式重试动作的路径段。
	retrySegment = "retry"
	// retryEligibilitySegment 是只读重试资格查询的路径段。
	retryEligibilitySegment = "retry-eligibility"
)

// RetryTaskRequest 是显式重试请求的请求体。
//
// 只接受执行参数：任务标识来自路径，重开哪个执行周期、用哪些步骤完全由服务端依据
// 持久化事实决定，调用方不能指定步骤列表、Session 路径、工作目录或角色覆盖。
type RetryTaskRequest struct {
	// Prompt 是可选补充说明，会追加在计划与每一步骤的提示词之后。
	Prompt string `json:"prompt"`
	// TimeoutSeconds 是单个步骤开发阶段的超时秒数，0 表示使用任务配置或服务端默认值。
	TimeoutSeconds int `json:"timeout_seconds"`
	// ValidationTimeoutSeconds 是单个步骤验证阶段的超时秒数，0 表示使用服务端默认值。
	ValidationTimeoutSeconds int `json:"validation_timeout_seconds"`
	// PlanTimeoutSeconds 是本次规划调用的超时秒数，0 表示使用任务配置或服务端默认值。
	PlanTimeoutSeconds int `json:"plan_timeout_seconds"`
}

// RetryTaskResponse 是一次显式重试的结果。
//
// 结构显式区分三件事：重试前的状态、当前真实状态，以及编排是否真的启动。
// `workflow_started` 为 false 时任务已进入新周期但没有启动编排，调用方不得把它当作
// 已开始执行。
type RetryTaskResponse struct {
	TaskID string `json:"task_id"`
	// PreviousStatus 是重试前的任务状态（通常是 failed）。
	PreviousStatus string `json:"previous_status"`
	// TaskStatus 是重试结束后读取到的任务真实状态。
	TaskStatus string `json:"task_status"`
	// WorkflowStarted 表示本次重试真的启动了工作流推进。
	WorkflowStarted bool `json:"workflow_started"`
	// Run 是启动后的执行记录，未启动时为空。
	Run *WorkflowRunResponse `json:"run,omitempty"`
	// FailureStage / Failure 是启动流程失败时的阶段与原因摘要。
	FailureStage string    `json:"failure_stage,omitempty"`
	Failure      string    `json:"failure,omitempty"`
	StartedAt    time.Time `json:"started_at,omitempty"`
	FinishedAt   time.Time `json:"finished_at,omitempty"`
}

// RetryEligibilityResponse 是只读的重试资格结论。
type RetryEligibilityResponse struct {
	TaskID string `json:"task_id"`
	// TaskStatus 是任务当前状态。
	TaskStatus string `json:"task_status"`
	// CanRetry 表示当前没有阻塞项。
	CanRetry bool `json:"can_retry"`
	// Blocking 是阻塞项分类列表（稳定字符串）。
	Blocking []string `json:"blocking"`
	// Summary 是可读说明。
	Summary string `json:"summary"`
}

// toRetryRequest 把请求体转换为应用层请求。
func (b RetryTaskRequest) toRetryRequest() (app.TaskRetryRequest, error) {
	timeout, validationTimeout, err := workflowTimeouts(b.TimeoutSeconds, b.ValidationTimeoutSeconds)
	if err != nil {
		return app.TaskRetryRequest{}, err
	}
	planTimeout, err := optionalTimeout(b.PlanTimeoutSeconds, "规划超时秒数")
	if err != nil {
		return app.TaskRetryRequest{}, err
	}
	return app.TaskRetryRequest{
		Prompt:            b.Prompt,
		Timeout:           timeout,
		ValidationTimeout: validationTimeout,
		PlanTimeout:       planTimeout,
	}, nil
}

// retryTaskResponse 把重试结果转换为对外表示。
func retryTaskResponse(result app.TaskRetryResult) RetryTaskResponse {
	response := RetryTaskResponse{
		TaskID:          result.TaskID.String(),
		PreviousStatus:  string(result.PreviousStatus),
		TaskStatus:      string(result.TaskStatus),
		WorkflowStarted: result.WorkflowStarted,
		FailureStage:    result.FailureStage,
		Failure:         result.Failure,
		StartedAt:       result.Launch.StartedAt,
		FinishedAt:      result.Launch.FinishedAt,
	}
	if result.WorkflowStarted {
		run := workflowRunResponse(result.Launch.Run)
		response.Run = &run
	}
	return response
}

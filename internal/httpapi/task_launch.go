package httpapi

import (
	"errors"
	"time"

	"github.com/lingting/agentflow/internal/app"
)

// startSegment 是统一任务启动动作的路径段。
const startSegment = "start"

// StartTaskRequest 是统一任务启动请求的请求体。
//
// 只接受执行参数：任务标识来自路径，要不要建容器、要不要生成计划完全由服务端依据
// 数据库事实决定，调用方不能指定容器、步骤列表、Session 路径、工作目录或角色覆盖。
type StartTaskRequest struct {
	// Prompt 是可选补充说明，会追加在计划与每一步骤的提示词之后。
	Prompt string `json:"prompt"`
	// TimeoutSeconds 是单个步骤开发阶段的超时秒数，0 表示使用任务配置或服务端默认值。
	TimeoutSeconds int `json:"timeout_seconds"`
	// ValidationTimeoutSeconds 是单个步骤验证阶段的超时秒数，0 表示使用服务端默认值。
	ValidationTimeoutSeconds int `json:"validation_timeout_seconds"`
	// PlanTimeoutSeconds 是本次规划调用的超时秒数，0 表示使用任务配置或服务端默认值。
	PlanTimeoutSeconds int `json:"plan_timeout_seconds"`
}

// StartTaskResponse 是一次统一启动的结果。
//
// 结构显式区分四件事：走到了哪个阶段、任务当前真实状态、计划是否真的写入数据库、
// 以及工作流是否真的启动。`workflow_started` 为 false 时不得把任务展示为已开始执行。
type StartTaskResponse struct {
	TaskID string `json:"task_id"`
	// Stage 是本次启动最后进入的阶段：validate / container / workspace / plan / workflow。
	Stage string `json:"stage"`
	// TaskStatus 是收尾后读取到的任务真实状态。
	TaskStatus string `json:"task_status"`
	// ContainerID 是本次启动使用的容器登记记录 ID，未准备时为空。
	ContainerID string `json:"container_id,omitempty"`
	// ContainerPrepared 表示本次调用真的创建了容器。
	ContainerPrepared bool `json:"container_prepared"`
	// WorkspaceStatus 是本次启动观察到的任务级工作区初始化状态。
	//
	// 为空表示没有走到工作区阶段，或该任务在当前容器上早已就绪。只有 succeeded /
	// skipped 表示代码已就绪；其余取值都不是成功。
	WorkspaceStatus string `json:"workspace_status,omitempty"`
	// WorkspaceCommit 是工作区初始化核验到的 commit SHA。
	WorkspaceCommit string `json:"workspace_commit,omitempty"`
	// PlanPersisted 表示计划是否已完整写入数据库。
	PlanPersisted bool `json:"plan_persisted"`
	// PlanSteps 是已持久化的计划步骤，按序号升序排列。
	PlanSteps []PlanStepResponse `json:"plan_steps"`
	// WorkflowStarted 表示本次调用真的启动了工作流推进。
	WorkflowStarted bool `json:"workflow_started"`
	// Run 是启动后的执行记录，未启动时为空对象。
	Run *WorkflowRunResponse `json:"run,omitempty"`
	// FailureStage / Failure 是失败阶段与原因摘要，成功时为空。
	FailureStage string    `json:"failure_stage,omitempty"`
	Failure      string    `json:"failure,omitempty"`
	StartedAt    time.Time `json:"started_at,omitempty"`
	FinishedAt   time.Time `json:"finished_at,omitempty"`
}

// toLaunchRequest 把请求体转换为应用层请求。
func (b StartTaskRequest) toLaunchRequest(taskID string) (app.TaskLaunchRequest, error) {
	timeout, validationTimeout, err := workflowTimeouts(
		b.TimeoutSeconds,
		b.ValidationTimeoutSeconds,
	)
	if err != nil {
		return app.TaskLaunchRequest{}, err
	}
	planTimeout, err := optionalTimeout(b.PlanTimeoutSeconds, "规划超时秒数")
	if err != nil {
		return app.TaskLaunchRequest{}, err
	}
	return app.TaskLaunchRequest{
		TaskID:            taskID,
		Prompt:            b.Prompt,
		Timeout:           timeout,
		ValidationTimeout: validationTimeout,
		PlanTimeout:       planTimeout,
	}, nil
}

// optionalTimeout 校验并转换可选的超时秒数。
func optionalTimeout(seconds int, label string) (time.Duration, error) {
	if seconds < 0 || seconds > maxExecuteTimeoutSeconds {
		return 0, errors.Join(
			app.ErrTaskLaunchInvalidInput,
			errors.New(label+"必须在 0 到 21600 之间"),
		)
	}
	return time.Duration(seconds) * time.Second, nil
}

// startTaskResponse 把启动结果转换为对外表示。
func startTaskResponse(result app.TaskLaunchResult) StartTaskResponse {
	steps := make([]PlanStepResponse, 0, len(result.PlanSteps))
	for _, step := range result.PlanSteps {
		steps = append(steps, PlanStepResponse{
			StepID:         step.ID.String(),
			Sequence:       step.Sequence,
			Title:          step.Title,
			Type:           string(step.Type),
			Status:         string(step.Status),
			RoleID:         step.RoleID.String(),
			RequiredChecks: requiredCheckNames(step),
		})
	}
	response := StartTaskResponse{
		TaskID:            result.TaskID.String(),
		Stage:             result.Stage.String(),
		TaskStatus:        string(result.TaskStatus),
		ContainerID:       result.ContainerID,
		ContainerPrepared: result.ContainerPrepared,
		WorkspaceStatus:   result.WorkspaceStatus.String(),
		WorkspaceCommit:   result.WorkspaceCommit,
		PlanPersisted:     result.PlanPersisted,
		PlanSteps:         steps,
		WorkflowStarted:   result.WorkflowStarted,
		FailureStage:      result.FailureStage,
		Failure:           result.Failure,
		StartedAt:         result.StartedAt,
		FinishedAt:        result.FinishedAt,
	}
	if result.WorkflowStarted {
		run := workflowRunResponse(result.Run)
		response.Run = &run
	}
	return response
}

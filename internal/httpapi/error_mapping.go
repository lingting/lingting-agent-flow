package httpapi

import (
	"net/http"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/docker"
	"github.com/lingting/agentflow/internal/domain"
	"github.com/lingting/agentflow/internal/storage"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// NewErrorTable 构造类型化路由使用的全局错误映射表。
//
// 表是运行期与生成期的唯一来源：internal/apigen 从本函数的字面量声明中提取同样的规则
// 写入 IR（TypeScript SDK 用），因此新增或调整规则只改这一处，不在别处复述。
//
// 顺序即匹配顺序，按错误类别的严重度排布：请求不合法 → 目标不存在 → 状态冲突 → 前置
// 条件缺失 → 执行失败 → 持久化不完整 → 类型规则 → 能力不可用。同一错误同时满足多条
// 规则时，先声明的规则生效（例如 errors.Join 起来的多个类别）。
//
// 规则只表达 (状态码, 错误码)；文案由映射层取错误自身文本，未命中任何规则时才隐藏为
// 「服务内部错误」。凡是"某个接口要把同一错误说得更具体"的需求，都属于 Handler 侧提供
// 文案或载荷（apikit.Fail），不在这里按接口分叉。
func NewErrorTable() *apikit.ErrorTable {
	return apikit.NewErrorTable([]apikit.Rule{
		// 400 invalid_request：请求内容或参数不合法。
		{Err: app.ErrCodeInitInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrTaskInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrEnvironmentInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrHistoryInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrExecutionRecordInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrHostInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrPlanningRuntimeInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrPlanningAnalysisInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrPlanningSessionInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrProjectInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrProjectExecutionInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrRequirementInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrRoleInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrStepExecutionInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrStepWorkflowInvalidConfig, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrContainerInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrTaskLaunchInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrTaskWorkspaceInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrWorkflowInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrPlanInvalidOutput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: app.ErrValidationInvalidInput, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: domain.ErrInvalidValue, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: domain.ErrEmptyID, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},
		{Err: docker.ErrInvalidContext, Status: http.StatusBadRequest, Code: apikit.CodeInvalidRequest},

		// 404 not_found：接口或目标资源不存在。
		{Err: app.ErrCodeInitNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrTaskNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrEnvironmentHostNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrEnvironmentNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrEnvironmentVersionNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrEnvironmentBuildLogMissing, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrHistoryNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrExecutionRecordNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrPlanningRuntimeNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrPlanningAnalysisNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrPlanningSessionNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrProjectNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrProjectExecutionNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrRequirementNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrRequirementRevisionNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrRoleNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrStepExecutionNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrValidationNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrContainerTaskNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrContainerNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrTaskLaunchNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrTaskRetryNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: app.ErrWorkflowNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},
		{Err: storage.ErrNotFound, Status: http.StatusNotFound, Code: apikit.CodeNotFound},

		// 409：状态冲突，当前资源状态不允许该操作。
		{Err: app.ErrCodeInitConflict, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrTaskStateConflict, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrPlanningRuntimeConflict, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrPlanningRuntimeUncertain, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrPlanningAnalysisConflict, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrPlanningSessionStateConflict, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrProjectStateConflict, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrProjectExecutionBusy, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrProjectExecutionNotRunning, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrProjectExecutionNoTasks, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrRequirementStateConflict, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrStepExecutionConflict, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrStepWorkflowCycleDenied, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrValidationConflict, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrContainerOwnershipRejected, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrContainerOperationRejected, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrTaskLaunchConflict, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrTaskWorkspaceConflict, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrTaskWorkspaceUncertain, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrTaskRetryConflict, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: app.ErrWorkflowConflict, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: domain.ErrInvalidState, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: domain.ErrInvalidTransition, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: domain.ErrStepExecutionBlocked, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: domain.ErrValidationBlocked, Status: http.StatusConflict, Code: apikit.CodeConflict},
		{Err: storage.ErrConflict, Status: http.StatusConflict, Code: apikit.CodeConflict},
		// 同一路径上已有构建在进行：冲突类别，但错误码专门表达"等待而不是重试"。
		{
			Err:    app.ErrEnvironmentBuildInProgress,
			Status: http.StatusConflict,
			Code:   apikit.CodeEnvironmentBuildInProgress,
		},

		// 412 precondition_failed：执行所需的前置条件尚未满足。
		{Err: app.ErrCodeInitPrerequisite, Status: http.StatusPreconditionFailed, Code: apikit.CodePreconditionFailed},
		{Err: app.ErrHostValidationUnavailable, Status: http.StatusPreconditionFailed, Code: apikit.CodePreconditionFailed},
		{Err: app.ErrHostKeyUntrusted, Status: http.StatusPreconditionFailed, Code: apikit.CodePreconditionFailed},
		{
			Err:    app.ErrPlanningRuntimePrerequisite,
			Status: http.StatusPreconditionFailed,
			Code:   apikit.CodePreconditionFailed,
		},
		{Err: app.ErrProjectExecutionBlocked, Status: http.StatusPreconditionFailed, Code: apikit.CodePreconditionFailed},
		{
			Err:    app.ErrProjectExecutionPrerequisite,
			Status: http.StatusPreconditionFailed,
			Code:   apikit.CodePreconditionFailed,
		},
		{Err: app.ErrRequirementPrerequisite, Status: http.StatusPreconditionFailed, Code: apikit.CodePreconditionFailed},
		{Err: app.ErrStepExecutionPrerequisite, Status: http.StatusPreconditionFailed, Code: apikit.CodePreconditionFailed},
		{Err: app.ErrTaskLaunchPrerequisite, Status: http.StatusPreconditionFailed, Code: apikit.CodePreconditionFailed},
		{Err: app.ErrTaskWorkspacePrerequisite, Status: http.StatusPreconditionFailed, Code: apikit.CodePreconditionFailed},
		{Err: app.ErrTaskRetryPrerequisite, Status: http.StatusPreconditionFailed, Code: apikit.CodePreconditionFailed},
		{Err: app.ErrValidationPrerequisite, Status: http.StatusPreconditionFailed, Code: apikit.CodePreconditionFailed},
		{Err: app.ErrWorkflowPrerequisite, Status: http.StatusPreconditionFailed, Code: apikit.CodePreconditionFailed},
		{Err: domain.ErrValidationPrerequisite, Status: http.StatusPreconditionFailed, Code: apikit.CodePreconditionFailed},

		// 500 execution_failed：执行已经发生但没有成功，文案要如实返回。
		{Err: app.ErrCodeInitFailed, Status: http.StatusInternalServerError, Code: apikit.CodeExecutionFailed},
		{Err: app.ErrPlanningAnalysisAgentFailed, Status: http.StatusInternalServerError, Code: apikit.CodeExecutionFailed},
		{Err: app.ErrPlanningAnalysisOutputInvalid, Status: http.StatusInternalServerError, Code: apikit.CodeExecutionFailed},
		{Err: app.ErrPlanningRuntimeFailed, Status: http.StatusInternalServerError, Code: apikit.CodeExecutionFailed},
		{Err: app.ErrContainerOperationFailed, Status: http.StatusInternalServerError, Code: apikit.CodeExecutionFailed},
		{Err: app.ErrContainerOperationUncertain, Status: http.StatusInternalServerError, Code: apikit.CodeExecutionFailed},

		// 500 execution_not_persisted：执行已结束，但最终状态没有可靠写入。
		{Err: app.ErrCodeInitNotPersisted, Status: http.StatusInternalServerError, Code: apikit.CodeExecutionNotPersisted},
		{
			Err:    app.ErrPlanningAnalysisNotPersisted,
			Status: http.StatusInternalServerError,
			Code:   apikit.CodeExecutionNotPersisted,
		},
		{
			Err:    app.ErrPlanningRuntimeNotPersisted,
			Status: http.StatusInternalServerError,
			Code:   apikit.CodeExecutionNotPersisted,
		},
		{
			// 必须排在 ErrTaskLaunchFailed / ErrTaskRetryFailed 之前：启动与重试流程会把
			// 底层错误包进自己的宽泛哨兵里，"工作区结果未落库"比"流程未成功"更具体。
			Err:    app.ErrTaskWorkspaceNotPersisted,
			Status: http.StatusInternalServerError,
			Code:   apikit.CodeExecutionNotPersisted,
		},
		{Err: app.ErrValidationNotPersisted, Status: http.StatusInternalServerError, Code: apikit.CodeExecutionNotPersisted},
		{Err: storage.ErrInvalidData, Status: http.StatusInternalServerError, Code: apikit.CodeExecutionNotPersisted},
		// 宽泛包装哨兵必须排在更具体的类别之后：启动与重试流程把底层错误包进它们，
		// 放在前面会把底层更准确的结论（例如 ErrTaskWorkspaceNotPersisted）吞成 execution_failed。
		{Err: app.ErrTaskLaunchFailed, Status: http.StatusInternalServerError, Code: apikit.CodeExecutionFailed},
		{Err: app.ErrTaskRetryFailed, Status: http.StatusInternalServerError, Code: apikit.CodeExecutionFailed},

		// 500 environment_init_failed：远程初始化失败的底层原因各不相同，按类型分类。
		{
			Type:   app.EnvironmentInitError{},
			Status: http.StatusInternalServerError,
			Code:   apikit.CodeEnvironmentInitFailed,
		},

		// 503：能力未装配或已停止。文案要说明是哪一项能力，不折叠成内部错误。
		{
			Err:    app.ErrEnvironmentBuildStopped,
			Status: http.StatusServiceUnavailable,
			Code:   apikit.CodeEnvironmentUnavailable,
		},
		{Err: app.ErrProjectExecutionUnavailable, Status: http.StatusServiceUnavailable, Code: apikit.CodeInternal},
		{Err: app.ErrRequirementDeleteUnavailable, Status: http.StatusServiceUnavailable, Code: apikit.CodeInternal},
		{Err: app.ErrTaskLaunchStopped, Status: http.StatusServiceUnavailable, Code: apikit.CodeInternal},
		{Err: app.ErrWorkflowStopped, Status: http.StatusServiceUnavailable, Code: apikit.CodeInternal},
	})
}

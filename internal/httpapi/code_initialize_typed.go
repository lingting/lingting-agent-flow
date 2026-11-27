package httpapi

import (
	"context"
	"errors"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// PathAttemptInitializeCode 是代码初始化路径。
const PathAttemptInitializeCode = PathStepAttempts + "/" + matchAttemptID + "/" + initializeCodeSegment

// CodeInitializeHandler 提供代码初始化的类型化接口。
//
// 该入口是同步的：只有容器内 Git 操作结束、初始化记录进入终态后才写出响应。
type CodeInitializeHandler struct {
	// service 为空时该路径任何方法都先返回 503。
	service *app.CodeInitializeService
}

// Initialize 处理一次代码初始化。
//
// @api POST PathAttemptInitializeCode
//
// 代码是否就绪与记录是否完整写入分开报告：两者任一不成立都返回 500，并带上真实原因。
func (h *CodeInitializeHandler) Initialize(
	ctx context.Context,
	taskID apikit.Path[string],
	stepID apikit.Path[string],
	attemptID apikit.Path[string],
	body apikit.OptionalBody[InitializeCodeRequest],
) (apikit.Success[InitializeCodeResponse], error) {
	request, err := body.Value().toAppRequest(taskID.Value(), stepID.Value(), attemptID.Value())
	if err != nil {
		return apikit.Success[InitializeCodeResponse]{}, err
	}
	result, err := h.service.Initialize(ctx, request)
	if err != nil {
		if errors.Is(err, app.ErrCodeInitFailed) {
			// 执行已经发生但没有成功：返回明确的执行失败，而不是内部错误。
			return apikit.Success[InitializeCodeResponse]{}, apikit.Failed(initializeFailureMessage(result), nil)
		}
		return apikit.Success[InitializeCodeResponse]{}, err
	}
	if !result.Persisted {
		return apikit.Success[InitializeCodeResponse]{}, apikit.NotPersisted(
			initializeNotPersistedMessage(result),
			nil,
		)
	}
	if !result.Succeeded {
		return apikit.Success[InitializeCodeResponse]{}, apikit.Failed(initializeFailureMessage(result), nil)
	}
	return apikit.NewSuccess(initializeCodeResponse(result)), nil
}

// Availability 报告代码初始化接口的依赖可用性。
func (h *CodeInitializeHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.service != nil,
		Message:   "代码初始化服务未初始化",
	}
}

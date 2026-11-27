package httpapi

import (
	"context"
	"errors"
	"strings"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// PathAttemptValidate 是尝试验证路径。
const PathAttemptValidate = PathStepAttempts + "/" + matchAttemptID + "/" + validateSegment

// ValidationHandler 提供确定性验证的类型化接口。
//
// 该入口是同步的：只有验证进入终态后才写出响应。验证本身已经由服务层持久化，
// 因此即使响应写入失败，验证记录与检查结果也不会丢失。
type ValidationHandler struct {
	// service 为空时该路径任何方法都先返回 503。
	service *app.ValidationService
}

// Validate 处理一次确定性验证。
//
// @api POST PathAttemptValidate
//
// 验证已经执行但结果未能可靠保存时仍然返回可诊断的结论摘要：调用方需要同时看到"结论是
// 什么"与"它没有被可靠保存"。
func (h *ValidationHandler) Validate(
	ctx context.Context,
	taskID apikit.Path[string],
	stepID apikit.Path[string],
	attemptID apikit.Path[string],
	body apikit.OptionalBody[ValidateAttemptRequest],
) (apikit.Success[ValidateAttemptResponse], error) {
	request, err := body.Value().toAppRequest(taskID.Value(), stepID.Value(), attemptID.Value())
	if err != nil {
		return apikit.Success[ValidateAttemptResponse]{}, err
	}
	result, err := h.service.Validate(ctx, request)
	if err != nil {
		if errors.Is(err, app.ErrValidationNotPersisted) {
			return apikit.Success[ValidateAttemptResponse]{}, apikit.NotPersisted(
				validationNotPersistedMessage(result),
				nil,
			)
		}
		return apikit.Success[ValidateAttemptResponse]{}, err
	}
	return apikit.NewSuccess(validateAttemptResponse(result)), nil
}

// Availability 报告验证接口的依赖可用性。
func (h *ValidationHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.service != nil,
		Message:   "验证服务未初始化",
	}
}

// validationNotPersistedMessage 生成"验证已执行但结果未可靠保存"的说明。
func validationNotPersistedMessage(result app.ValidationExecuteResult) string {
	message := "验证已执行，但结果未能可靠写入数据库"
	if len(result.PersistenceErrors) > 0 {
		message += ": " + strings.Join(result.PersistenceErrors, "；")
	}
	return message
}

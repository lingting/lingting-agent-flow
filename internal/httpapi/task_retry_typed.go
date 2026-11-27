package httpapi

import (
	"context"
	"strings"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/domain"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// 任务显式重试路径。
const (
	// PathTaskRetry 是显式重试动作路径。
	PathTaskRetry = PathTask + "/" + retrySegment
	// PathTaskRetryEligibility 是只读重试资格查询路径。
	PathTaskRetryEligibility = PathTask + "/" + retryEligibilitySegment
)

// TaskRetryHandler 提供任务显式重试的类型化接口。
type TaskRetryHandler struct {
	// service 为空时这些路径任何方法都先返回 503。
	service *app.TaskRetryService
}

// Retry 处理一次显式重试。
//
// @api POST PathTaskRetry
//
// 该入口是同步的：只有任务被重开、启动流程得出真实结论后才写出响应。
func (h *TaskRetryHandler) Retry(
	ctx context.Context,
	taskID apikit.Path[string],
	body apikit.OptionalBody[RetryTaskRequest],
) (apikit.Accepted[RetryTaskResponse], error) {
	request, err := body.Value().toRetryRequest()
	if err != nil {
		return apikit.Accepted[RetryTaskResponse]{}, err
	}
	result, err := h.service.Retry(ctx, taskID.Value(), request)
	if err != nil {
		return apikit.Accepted[RetryTaskResponse]{}, err
	}
	return apikit.NewAccepted(retryTaskResponse(result)), nil
}

// Eligibility 处理只读的重试资格查询。
//
// @api GET PathTaskRetryEligibility
//
// 只读：它不取任务执行权、不写任何状态，使用户能在执行重试之前看到阻塞项。
func (h *TaskRetryHandler) Eligibility(
	ctx context.Context,
	taskID apikit.Path[string],
) (apikit.Success[RetryEligibilityResponse], error) {
	decision, err := h.service.Eligibility(ctx, taskID.Value())
	if err != nil {
		return apikit.Success[RetryEligibilityResponse]{}, err
	}
	blocking := make([]string, 0, len(decision.Rejections))
	for _, reason := range decision.Rejections {
		blocking = append(blocking, string(reason))
	}
	summary := decision.Summary
	if !decision.Allowed {
		summary = domain.TaskRetrySummary(decision)
	}
	return apikit.NewSuccess(RetryEligibilityResponse{
		TaskID:     strings.TrimSpace(taskID.Value()),
		CanRetry:   decision.Allowed,
		Blocking:   blocking,
		Summary:    summary,
		TaskStatus: string(decision.TaskStatus),
	}), nil
}

// Availability 报告任务重试接口的依赖可用性。
func (h *TaskRetryHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.service != nil,
		Message:   "任务重试服务未初始化",
	}
}

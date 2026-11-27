package httpapi

import (
	"context"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// PathTaskStart 是统一任务启动路径。
const PathTaskStart = PathTask + "/" + startSegment

// TaskLaunchHandler 提供统一任务启动的类型化接口。
//
// 该入口是同步的：只有任务被真实启动、启动流程得出结论后才写出响应。工作流本身在
// 受生命周期管理的后台推进，因此调用方不能把 202 当作"已完成"。
type TaskLaunchHandler struct {
	// launch 为空时该路径任何方法都先返回 503。
	launch *app.TaskLaunchService
}

// Start 处理一次统一任务启动请求。
//
// @api POST PathTaskStart
//
// 失败结果仍携带可用的诊断信息（阶段、真实任务状态、已建容器），但接口必须以错误响应
// 结束：未启动工作流时返回 200 会让调用方误以为任务已在执行。
func (h *TaskLaunchHandler) Start(
	ctx context.Context,
	taskID apikit.Path[string],
	body apikit.OptionalBody[StartTaskRequest],
) (apikit.Accepted[StartTaskResponse], error) {
	request, err := body.Value().toLaunchRequest(taskID.Value())
	if err != nil {
		return apikit.Accepted[StartTaskResponse]{}, err
	}
	result, err := h.launch.Launch(ctx, request)
	if err != nil {
		return apikit.Accepted[StartTaskResponse]{}, err
	}
	return apikit.NewAccepted(startTaskResponse(result)), nil
}

// Availability 报告任务启动接口的依赖可用性。
func (h *TaskLaunchHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.launch != nil,
		Message:   "任务启动服务未初始化",
	}
}

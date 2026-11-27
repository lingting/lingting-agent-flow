package httpapi

import (
	"context"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/domain"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// 任务容器路径。
const (
	// PathTaskContainers 是任务下容器记录的集合路径。
	PathTaskContainers = PathTask + "/" + containersSegment
	// PathTaskContainerDelete 是删除容器的动作路径。
	PathTaskContainerDelete = PathTaskContainers + "/" + matchContainerID + "/" + containerDeleteSegment
	// PathTaskContainerDetach 是脱离管理的动作路径。
	PathTaskContainerDetach = PathTaskContainers + "/" + matchContainerID + "/" + containerDetachSegment
)

// TaskContainerHandler 提供任务容器的只读查询与显式处置。
type TaskContainerHandler struct {
	// service 为空时这些路径任何方法都先返回 503。
	service *app.TaskContainerDisposalService
}

// List 处理任务下容器记录的列表查询。
//
// @api GET PathTaskContainers
//
// 只读：不建立 SSH / Docker 会话、不修改记录、不推进任务状态。因此容器列表在服务缺少
// 远程能力时仍然可用，返回的是数据库中的真实登记记录。
func (h *TaskContainerHandler) List(
	ctx context.Context,
	taskID apikit.Path[string],
) (apikit.Success[TaskContainerListResponse], error) {
	views, err := h.service.TaskContainers(ctx, app.TaskContainersRequest{TaskID: taskID.Value()})
	if err != nil {
		return apikit.Success[TaskContainerListResponse]{}, err
	}
	return apikit.NewSuccess(taskContainerListResponse(views)), nil
}

// Delete 处理删除容器。
//
// @api POST PathTaskContainerDelete
//
// 删除会删除容器（以及服务端规则允许清理的任务级临时资源）。失败一律使用统一错误结构：
// 调用方按错误代码区分"没有执行"（409）与"远程或本地环节失败、结果不确定"
// （500 + execution_failed），然后重新读取容器列表确认真实状态。
func (h *TaskContainerHandler) Delete(
	ctx context.Context,
	taskID apikit.Path[string],
	containerID apikit.Path[string],
) (apikit.Success[ContainerDisposalResponse], error) {
	return h.dispose(ctx, taskID, containerID, app.ContainerDisposalAction(containerDeleteSegment))
}

// Detach 处理脱离管理。
//
// @api POST PathTaskContainerDetach
//
// 脱离管理只保留现场并放弃自动管理权，与删除是两个独立接口。
func (h *TaskContainerHandler) Detach(
	ctx context.Context,
	taskID apikit.Path[string],
	containerID apikit.Path[string],
) (apikit.Success[ContainerDisposalResponse], error) {
	return h.dispose(ctx, taskID, containerID, app.ContainerDisposalAction(containerDetachSegment))
}

// dispose 是 delete 与 detach 的共同实现。
func (h *TaskContainerHandler) dispose(
	ctx context.Context,
	taskID apikit.Path[string],
	containerID apikit.Path[string],
	action app.ContainerDisposalAction,
) (apikit.Success[ContainerDisposalResponse], error) {
	result, err := h.service.Disposal(ctx, app.TaskContainerDisposalRequest{
		TaskID:      taskID.Value(),
		ContainerID: containerID.Value(),
		Action:      action,
		Reason:      domain.ContainerEndReasonManual,
	})
	if err != nil {
		return apikit.Success[ContainerDisposalResponse]{}, err
	}
	return apikit.NewSuccess(containerDisposalResponse(result, action)), nil
}

// Availability 报告任务容器接口的依赖可用性。
func (h *TaskContainerHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.service != nil,
		Message:   "任务容器服务未初始化",
	}
}

package httpapi

import (
	"time"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/domain"
)

// 任务容器接口的路径段。
//
// 两条路径都挂在单任务之下，形状不同：
//   - `{taskID}/containers` 是只读的容器记录列表（2 段）；
//   - `{taskID}/containers/{containerID}/delete` 与 `.../detach` 是显式处置动作（4 段）。
//
// 动作放在容器标识之后，使"操作对象"在路径上显式可见；处置动作必须同时给出
// 任务与容器两个标识，而归属是否成立完全由应用层依据数据库记录判定。
const (
	// containersSegment 是任务下容器记录的集合路径段。
	containersSegment = "containers"
	// containerDeleteSegment 是删除容器的动作路径段。
	containerDeleteSegment = "delete"
	// containerDetachSegment 是脱离管理的动作路径段。
	containerDetachSegment = "detach"
)

// TaskContainerResponse 是一条任务容器的对外表示。
//
// 字段全部来自数据库中的容器登记记录，只暴露"处置时需要看到的事实"：
//   - 管理状态、Docker 观测状态、脱离标记与结束原因分别输出，不压缩成一个结论；
//   - `origin` 说明这条记录与任务的关联方式（当前代次 / 历史代次），前端不得自行猜测；
//   - 不输出镜像引用、构建哈希、执行节点凭据或任何远程连接信息。
type TaskContainerResponse struct {
	// ID 是容器登记记录标识，也是两个处置动作路径里的标识。
	ID string `json:"id"`
	// TaskID 是登记的任务归属，未登记时为空。
	TaskID string `json:"task_id,omitempty"`
	// Name 是容器名称。
	Name string `json:"name"`
	// State 是 AgentFlow 的容器管理状态。
	State string `json:"state"`
	// DockerState 是最近一次观测到的 Docker 状态。
	DockerState string `json:"docker_state"`
	// Detached 表示容器已脱离 AgentFlow 自动管理。
	Detached bool `json:"detached"`
	// DetachedAt 是脱离管理的时间，未脱离时缺省。
	DetachedAt *time.Time `json:"detached_at,omitempty"`
	// EndReason 是生命周期结束原因，未结束时为空字符串。
	EndReason string `json:"end_reason"`
	// Origin 是该记录与任务的关联方式：current 或 history。
	Origin string `json:"origin"`
	// CreatedAt 是容器创建时间。
	CreatedAt time.Time `json:"created_at"`
	// FinishedAt 是生命周期结束时间，未结束时缺省。
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	// UpdatedAt 是记录最后更新时间。
	UpdatedAt time.Time `json:"updated_at"`
}

// TaskContainerListResponse 是任务下容器记录的列表响应。
//
// 与代码保存记录列表一致使用 `records` + `total`：容器记录按任务归属且数量有限，
// 因此不引入分页，`total` 即本次返回的记录数。
type TaskContainerListResponse struct {
	Records []TaskContainerResponse `json:"records"`
	Total   int                     `json:"total"`
}

// ContainerDisposalResponse 是一次显式处置的响应。
//
// 三个事实分别输出，不得互相替代：
//   - `outcome` 是本次处置的应用层结论（completed / failed / uncertain）；
//   - `action` 是本次动作（delete / detach），使响应自证语义，不与"停止"混淆；
//   - `container` 是处置后重新读取的真实记录，而不是请求前的旧副本。
type ContainerDisposalResponse struct {
	// TaskID 是任务标识。
	TaskID string `json:"task_id"`
	// Action 是本次动作。
	Action string `json:"action"`
	// Outcome 是本次处置结论。
	Outcome string `json:"outcome"`
	// Detail 是可读说明；失败时是服务端真实原因。
	Detail string `json:"detail,omitempty"`
	// Container 是处置后的容器登记记录。
	Container TaskContainerResponse `json:"container"`
}

// taskContainerListResponse 把应用层视图转换为列表响应。
func taskContainerListResponse(
	views []app.TaskContainerView,
) TaskContainerListResponse {
	response := TaskContainerListResponse{
		Records: make([]TaskContainerResponse, 0, len(views)),
		Total:   len(views),
	}
	for _, view := range views {
		response.Records = append(response.Records, taskContainerResponse(view.Container, view.Origin))
	}
	return response
}

// containerDisposalResponse 把处置结果转换为对外表示。
func containerDisposalResponse(
	result app.TaskContainerDisposalResult,
	action app.ContainerDisposalAction,
) ContainerDisposalResponse {
	return ContainerDisposalResponse{
		TaskID:  result.TaskID.String(),
		Action:  action.String(),
		Outcome: result.Outcome.String(),
		Detail:  result.Detail,
		// 处置结论里没有关联方式：它描述的是这一条记录本身，origin 由列表接口给出。
		Container: taskContainerResponse(result.Container, ""),
	}
}

// taskContainerResponse 转换单条任务容器记录。
func taskContainerResponse(
	container domain.Container,
	origin app.ContainerOrigin,
) TaskContainerResponse {
	response := TaskContainerResponse{
		ID:          container.ID.String(),
		Name:        container.Name,
		State:       container.State.String(),
		DockerState: container.DockerState.String(),
		Detached:    container.Detached,
		DetachedAt:  container.DetachedAt,
		EndReason:   container.EndReason.String(),
		Origin:      origin.String(),
		CreatedAt:   container.CreatedAt,
		FinishedAt:  container.FinishedAt,
		UpdatedAt:   container.UpdatedAt,
	}
	if container.TaskID != nil {
		response.TaskID = container.TaskID.String()
	}
	return response
}

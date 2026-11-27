package httpapi

import (
	"time"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/domain"
)

// 规划会话与规划运行时的路径段。
const (
	// PathPlanningSessions 是规划会话集合路径。
	PathPlanningSessions = APIPrefix + "/planning/sessions"
	// planningRuntimeSegment 是规划运行时子资源路径段。
	planningRuntimeSegment = "runtime"
	// planningPrepareSegment 是准备（或复用）规划运行环境的动作路径段。
	planningPrepareSegment = "prepare"
	// planningReleaseSegment 是释放规划运行环境的动作路径段。
	planningReleaseSegment = "release"
)

// 本文件定义规划会话与规划运行时的对外表示与转换函数。
//
// 转换只做字段搬运：状态取值原样输出，未知状态不归一化；接口返回的事实与生产服务
// 完全一致，不存在"接口说资源还在、服务却认为已经释放"的第二套判断。

// PlanningSessionResponse 是单个规划会话的对外表示。
//
// 字段一一对应持久化事实，不做状态归一化：未知状态按原值输出，`host_id` 缺失表示
// 尚未绑定执行节点，`container_id` 与 `source_commit` 缺失表示运行环境尚未准备。
type PlanningSessionResponse struct {
	// ID 是规划会话标识。
	ID string `json:"id"`
	// ProjectID 是会话所属项目标识。
	ProjectID string `json:"project_id"`
	// Status 是持久化的会话状态，未知取值原样输出。
	Status string `json:"status"`
	// HostID 是绑定的执行节点标识，尚未绑定时省略。
	HostID string `json:"host_id,omitempty"`
	// ContainerID 是规划容器登记记录标识，尚未准备时省略。
	ContainerID string `json:"container_id,omitempty"`
	// SourceCommit 是规划容器内代码快照固定的 commit SHA。
	SourceCommit string `json:"source_commit,omitempty"`
	// AnalystSessionID 是需求分析师角色的 Pi 侧会话标识。
	AnalystSessionID string `json:"analyst_session_id,omitempty"`
	// PlannerSessionID 是方案规划师角色的 Pi 侧会话标识。
	PlannerSessionID string `json:"planner_session_id,omitempty"`
	// AdoptedRevisionID 是已采纳的方案版本标识，只有已确认会话才有值。
	AdoptedRevisionID string `json:"adopted_revision_id,omitempty"`
	// ErrorSummary 是最近一次分析失败的摘要。
	ErrorSummary string `json:"error_summary,omitempty"`
	// CreatedAt 是会话创建时间。
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt 是会话最后更新时间。
	UpdatedAt time.Time `json:"updated_at"`
	// FinishedAt 是会话结束时间，未结束时省略。
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// PlanningSessionDetailResponse 是单会话查询的响应体。
type PlanningSessionDetailResponse struct {
	Session PlanningSessionResponse `json:"session"`
}

// PlanningRuntimeResourceResponse 是单个远程资源的现场核验结论。
//
// `presence` 的四个取值必须能区分事实与推断：远程读取失败只能是 `unknown`，不会被
// 映射为 `absent`；归属不一致是 `mismatch`，表示现场需要人工处置。
type PlanningRuntimeResourceResponse struct {
	// Presence 是核验结论：present / absent / unknown / mismatch。
	Presence string `json:"presence"`
	// Detail 是可公开的诊断说明。
	Detail string `json:"detail,omitempty"`
}

// PlanningRuntimeContainerResponse 是规划容器与一次性准备容器的现场核验结论。
type PlanningRuntimeContainerResponse struct {
	PlanningRuntimeResourceResponse
	// Name 是用于定位的名称：规划容器用登记名称，准备容器用固定名称。
	Name string `json:"name,omitempty"`
	// DockerID 是远端实际容器 ID，未能确认时为空。
	DockerID string `json:"docker_id,omitempty"`
	// DockerState 是远端 Docker 状态。
	DockerState string `json:"docker_state,omitempty"`
	// Running 表示已确认处于运行状态。
	Running bool `json:"running"`
}

// PlanningRuntimeSnapshotResponse 是固定 commit 快照卷的现场核验结论。
type PlanningRuntimeSnapshotResponse struct {
	PlanningRuntimeResourceResponse
	// VolumeName 是由会话与执行节点推导出的快照卷名称。
	VolumeName string `json:"volume_name,omitempty"`
	// Commit 是只读核验得到的远端实际 commit，未能确认时为空。
	Commit string `json:"commit,omitempty"`
	// CommitVerified 表示远端实际 commit 已经核验。
	CommitVerified bool `json:"commit_verified"`
	// CommitMatches 表示实际 commit 与数据库记录的 SourceCommit 一致。
	CommitMatches bool `json:"commit_matches"`
}

// PlanningRuntimeInspectionResponse 是规划运行时现场核验的响应体。
type PlanningRuntimeInspectionResponse struct {
	// Session 是数据库中的规划会话记录（核验不改写它）。
	Session PlanningSessionResponse `json:"session"`
	// HostID 是会话绑定的执行节点标识，未绑定时省略。
	HostID string `json:"host_id,omitempty"`
	// HostName 是执行节点名称，未绑定时省略。
	HostName string `json:"host_name,omitempty"`
	// Container 是登记规划容器的现场。
	Container PlanningRuntimeContainerResponse `json:"container"`
	// PrepContainer 是一次性快照准备容器的现场。
	PrepContainer PlanningRuntimeContainerResponse `json:"prep_container"`
	// Snapshot 是快照卷的现场。
	Snapshot PlanningRuntimeSnapshotResponse `json:"snapshot"`
}

// PlanningRuntimeDetailResponse 是准备规划运行环境的结果。
type PlanningRuntimeDetailResponse struct {
	// Session 是写入运行期字段后的规划会话。
	Session PlanningSessionResponse `json:"session"`
	// HostID 是本次使用的执行节点标识。
	HostID string `json:"host_id"`
	// HostName 是本次使用的执行节点名称。
	HostName string `json:"host_name,omitempty"`
	// ContainerID 是规划容器登记记录标识。
	ContainerID string `json:"container_id,omitempty"`
	// DockerID 是远端 Docker 容器 ID。
	DockerID string `json:"docker_id,omitempty"`
	// CodeVolumeName 是承载固定 commit 快照的命名卷。
	CodeVolumeName string `json:"code_volume_name,omitempty"`
	// SourceCommit 是快照固定的完整 commit SHA。
	SourceCommit string `json:"source_commit,omitempty"`
	// SnapshotCreated 表示本次新建了快照卷。
	SnapshotCreated bool `json:"snapshot_created"`
	// SnapshotReused 表示复用并核验了已有快照卷。
	SnapshotReused bool `json:"snapshot_reused"`
	// ContainerReused 表示复用并核验了已登记的规划容器。
	ContainerReused bool `json:"container_reused"`
}

// PlanningRuntimeReleaseResponse 是释放规划运行环境的结果。
type PlanningRuntimeReleaseResponse struct {
	// Session 是清空运行时绑定后的规划会话。
	Session PlanningSessionResponse `json:"session"`
	// ContainerReleased 表示规划容器已确认删除或已不存在。
	ContainerReleased bool `json:"container_released"`
	// SnapshotReleased 表示快照卷已确认删除或已不存在。
	SnapshotReleased bool `json:"snapshot_released"`
}

// PlanningPrepareRequest 是准备规划运行环境的请求体。
//
// 请求体可整体省略：省略时执行节点取自规划会话已持久化的绑定，这正是进程重启后的
// 恢复路径。显式给出 host_id 时仍必须与会话已绑定的节点一致，否则生产服务返回冲突。
type PlanningPrepareRequest struct {
	// HostID 是可选执行节点标识。
	HostID string `json:"host_id"`
}

// planningHandler 处理规划会话业务、规划运行时诊断与两阶段分析接口。
func planningSessionResponse(session domain.PlanningSession) PlanningSessionResponse {
	response := PlanningSessionResponse{
		ID:               session.ID.String(),
		ProjectID:        session.ProjectID,
		Status:           string(session.Status),
		ContainerID:      session.ContainerID,
		SourceCommit:     session.SourceCommit,
		AnalystSessionID: session.AnalystSessionID,
		PlannerSessionID: session.PlannerSessionID,
		ErrorSummary:     session.ErrorSummary,
		CreatedAt:        session.CreatedAt,
		UpdatedAt:        session.UpdatedAt,
		FinishedAt:       session.FinishedAt,
	}
	if session.HostID != nil {
		response.HostID = session.HostID.String()
	}
	if session.AdoptedRevisionID != nil {
		response.AdoptedRevisionID = session.AdoptedRevisionID.String()
	}
	return response
}

// planningInspectionResponse 把现场核验结果转换为对外表示。
func planningInspectionResponse(
	inspection app.PlanningRuntimeInspection,
) PlanningRuntimeInspectionResponse {
	response := PlanningRuntimeInspectionResponse{
		Session:       planningSessionResponse(inspection.Session),
		Container:     planningContainerResponse(inspection.Container),
		PrepContainer: planningContainerResponse(inspection.PrepContainer),
		Snapshot: PlanningRuntimeSnapshotResponse{
			PlanningRuntimeResourceResponse: PlanningRuntimeResourceResponse{
				Presence: string(inspection.Snapshot.Presence),
				Detail:   inspection.Snapshot.Detail,
			},
			VolumeName:     inspection.Snapshot.VolumeName,
			Commit:         inspection.Snapshot.Commit,
			CommitVerified: inspection.Snapshot.CommitVerified,
			CommitMatches:  inspection.Snapshot.CommitMatches,
		},
	}
	if inspection.Host != nil {
		response.HostID = inspection.Host.ID.String()
		response.HostName = inspection.Host.Name
	}
	return response
}

// planningContainerResponse 把容器现场核验结果转换为对外表示。
func planningContainerResponse(
	inspection app.PlanningRuntimeContainerInspection,
) PlanningRuntimeContainerResponse {
	return PlanningRuntimeContainerResponse{
		PlanningRuntimeResourceResponse: PlanningRuntimeResourceResponse{
			Presence: string(inspection.Presence),
			Detail:   inspection.Detail,
		},
		Name:        inspection.Name,
		DockerID:    inspection.DockerID,
		DockerState: inspection.DockerState.String(),
		Running:     inspection.Running,
	}
}

// planningRuntimeDetailResponse 把准备结果转换为对外表示。
func planningRuntimeDetailResponse(
	detail app.PlanningRuntimeDetail,
) PlanningRuntimeDetailResponse {
	return PlanningRuntimeDetailResponse{
		Session:         planningSessionResponse(detail.Session),
		HostID:          detail.Host.ID.String(),
		HostName:        detail.Host.Name,
		ContainerID:     detail.Container.ID.String(),
		DockerID:        detail.Container.DockerID,
		CodeVolumeName:  detail.CodeVolumeName,
		SourceCommit:    detail.SourceCommit,
		SnapshotCreated: detail.SnapshotCreated,
		SnapshotReused:  detail.SnapshotReused,
		ContainerReused: detail.ContainerReused,
	}
}

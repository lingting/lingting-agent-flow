package httpapi

import (
	"time"

	"github.com/lingting/agentflow/internal/domain"
)

// 需求接口的路径段与路径前缀。
const (
	// PathRequirements 是正式需求集合路径。
	PathRequirements = APIPrefix + "/requirements"
	// planningConfirmSegment 是确认方案并生成正式实体的动作路径段。
	planningConfirmSegment = "confirm"
	// requirementsSegment 是项目下需求集合的子资源路径段。
	requirementsSegment = "requirements"
)

// RequirementResponse 是正式需求的对外表示。
//
// 字段与持久化事实一一对应，不做状态归一化：未知状态按原值输出，`project_id` /
// `planning_session_id` / `confirmed_at` 缺失表示该需求不是由确认流程生成的。
type RequirementResponse struct {
	// ID 是需求标识。
	ID string `json:"id"`
	// Title 是需求标题。
	Title string `json:"title"`
	// Description 是需求描述。
	Description string `json:"description"`
	// Priority 是需求优先级。
	Priority string `json:"priority"`
	// Status 是持久化的需求状态，未知取值原样输出。
	Status string `json:"status"`
	// Source 是需求来源。
	Source string `json:"source"`
	// ProjectID 是需求所属项目标识。
	ProjectID string `json:"project_id,omitempty"`
	// PlanningSessionID 是产生该需求的规划会话标识。
	PlanningSessionID string `json:"planning_session_id,omitempty"`
	// ConfirmedAt 是用户确认方案的时间。
	ConfirmedAt *time.Time `json:"confirmed_at,omitempty"`
	// CreatedAt 是需求创建时间。
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt 是需求最后更新时间。
	UpdatedAt time.Time `json:"updated_at"`
}

// RequirementTaskResponse 是确认生成的正式任务的对外表示。
//
// 它只输出任务自身的执行事实与配置摘要：`requirement_sequence` 是需求内顺序，
// `status` 是持久化状态（确认生成后为 queued）。接口不提供任何"开始执行"的语义。
type RequirementTaskResponse struct {
	// ID 是任务标识。
	ID string `json:"id"`
	// RequirementID 是任务所属需求。
	RequirementID string `json:"requirement_id"`
	// Status 是任务状态。
	Status string `json:"status"`
	// RequirementSequence 是任务在需求内的顺序，历史任务没有该事实时省略。
	RequirementSequence *int `json:"requirement_sequence,omitempty"`
	// HostID 是执行节点标识，本机执行时省略。
	HostID string `json:"host_id,omitempty"`
	// RepositoryPath 是仓库位置（已脱敏）。
	RepositoryPath string `json:"repository_path"`
	// BaseRef 是基础分支。
	BaseRef string `json:"base_ref"`
	// Goal 是任务目标描述（来自方案中的标题与描述）。
	Goal string `json:"goal"`
	// AcceptanceCriteria 是任务级验收条件。
	AcceptanceCriteria []string `json:"acceptance_criteria"`
	// CreatedAt 是任务创建时间。
	CreatedAt time.Time `json:"created_at"`
}

// ConfirmRequirementResponse 是一次确认的创建结果。
type ConfirmRequirementResponse struct {
	// Requirement 是本次创建的正式需求。
	Requirement RequirementResponse `json:"requirement"`
	// Tasks 是本次创建的正式任务，按 requirement_sequence 升序排列。
	Tasks []RequirementTaskResponse `json:"tasks"`
	// AdoptedRevisionID 是被采纳的方案版本标识。
	AdoptedRevisionID string `json:"adopted_revision_id"`
}

// RequirementDetailResponse 是需求详情：需求本身与按顺序排列的正式任务。
type RequirementDetailResponse struct {
	Requirement RequirementResponse       `json:"requirement"`
	Tasks       []RequirementTaskResponse `json:"tasks"`
}

// RequirementListResponse 是项目需求列表响应。
type RequirementListResponse struct {
	Records []RequirementResponse `json:"records"`
	Total   int                   `json:"total"`
}

// DeleteRequirementResponse 是一次需求逻辑删除的真实结果。
//
// 三项都来自同一个事务：`deleted_task_count` 是本次真正软删除的任务条数，
// `deleted_at` 是写进需求与任务记录的同一个时间。接口不返回"可能已删除"。
type DeleteRequirementResponse struct {
	// RequirementID 是被删除的需求标识。
	RequirementID string `json:"requirement_id"`
	// DeletedTaskCount 是随需求一起被软删除的关联任务数量。
	DeletedTaskCount int `json:"deleted_task_count"`
	// DeletedAt 是删除时间。
	DeletedAt time.Time `json:"deleted_at"`
}

// ConfirmRequirementRequest 是确认方案的请求体。
//
// 只接受两个标识与一个可选执行节点：需求标识、任务列表、任务顺序、任务配置、项目仓库
// 配置与任务状态全部由服务端依据已确认的 Revision 计算，未知字段一律拒绝。
type ConfirmRequirementRequest struct {
	// RevisionID 是用户指定采纳的方案版本标识。
	RevisionID string `json:"revision_id"`
	// HostID 是可选执行节点标识。
	HostID string `json:"host_id"`
}

// requirementResponse 把领域记录转换为对外表示。
func requirementResponse(requirement domain.Requirement) RequirementResponse {
	response := RequirementResponse{
		ID:          requirement.ID.String(),
		Title:       requirement.Title,
		Description: requirement.Description,
		Priority:    string(requirement.Priority),
		Status:      string(requirement.Status),
		Source:      string(requirement.Source),
		ProjectID:   requirement.ProjectID,
		ConfirmedAt: requirement.ConfirmedAt,
		CreatedAt:   requirement.CreatedAt,
		UpdatedAt:   requirement.UpdatedAt,
	}
	if requirement.PlanningSessionID != nil {
		response.PlanningSessionID = requirement.PlanningSessionID.String()
	}
	return response
}

// requirementTaskResponses 把正式任务列表转换为对外表示。
func requirementTaskResponses(tasks []domain.Task) []RequirementTaskResponse {
	records := make([]RequirementTaskResponse, 0, len(tasks))
	for _, task := range tasks {
		records = append(records, requirementTaskResponse(task))
	}
	return records
}

// requirementTaskResponse 把单个正式任务转换为对外表示。
func requirementTaskResponse(task domain.Task) RequirementTaskResponse {
	response := RequirementTaskResponse{
		ID:                  task.ID.String(),
		RequirementID:       task.RequirementID.String(),
		Status:              string(task.Status),
		RequirementSequence: task.RequirementSequence,
		RepositoryPath:      task.RepositoryPath,
		BaseRef:             task.BaseRef,
		Goal:                task.Config.Goal,
		AcceptanceCriteria:  task.Config.Verification.AcceptanceCriteria,
		CreatedAt:           task.CreatedAt,
	}
	if task.HostID != nil {
		response.HostID = task.HostID.String()
	}
	return response
}

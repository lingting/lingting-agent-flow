package httpapi

import (
	"encoding/json"
	"time"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/domain"
)

// 规划会话业务接口的路径段。
const (
	// planningMessagesSegment 是规划会话消息子资源路径段。
	planningMessagesSegment = "messages"
	// planningRevisionsSegment 是规划会话方案版本子资源路径段。
	planningRevisionsSegment = "revisions"
	// planningAnalysisSegment 是两阶段分析动作路径段。
	planningAnalysisSegment = "analysis"
	// planningAbandonSegment 是放弃规划动作路径段。
	planningAbandonSegment = "abandon"
)

// PlanningMessageResponse 是一条规划消息的对外表示。
type PlanningMessageResponse struct {
	// ID 是消息标识。
	ID string `json:"id"`
	// PlanningSessionID 是消息所属规划会话。
	PlanningSessionID string `json:"planning_session_id"`
	// Sequence 是会话内的消息序号。
	Sequence int `json:"sequence"`
	// SenderType 是发送方类型，未知取值原样输出。
	SenderType string `json:"sender_type"`
	// RoleID 是发送消息的角色配置标识，用户与系统消息省略。
	RoleID string `json:"role_id,omitempty"`
	// Content 是消息正文。
	Content string `json:"content"`
	// CreatedAt 是消息创建时间。
	CreatedAt time.Time `json:"created_at"`
}

// PlanningRevisionResponse 是一版规划快照的对外表示。
//
// 两个快照以原始 JSON 输出：它们已经是确定结构，接口层不再二次编码，避免预览内容与
// 落库内容出现差异。
type PlanningRevisionResponse struct {
	// ID 是方案版本标识。
	ID string `json:"id"`
	// PlanningSessionID 是版本所属规划会话。
	PlanningSessionID string `json:"planning_session_id"`
	// RevisionNumber 是会话内的版本号。
	RevisionNumber int `json:"revision_number"`
	// SnapshotVersion 是快照结构版本。
	SnapshotVersion int `json:"snapshot_version"`
	// RequirementAnalysis 是需求分析快照。
	RequirementAnalysis json.RawMessage `json:"requirement_analysis"`
	// ImplementationPlan 是实施方案快照。
	ImplementationPlan json.RawMessage `json:"implementation_plan"`
	// ValidationResult 是本轮结构化校验结论，尚未校验时省略。
	ValidationResult json.RawMessage `json:"validation_result,omitempty"`
	// CreatedAt 是版本生成时间。
	CreatedAt time.Time `json:"created_at"`
}

// PlanningMessageListResponse 是规划消息列表响应。
type PlanningMessageListResponse struct {
	Records []PlanningMessageResponse `json:"records"`
	Total   int                       `json:"total"`
}

// PlanningRevisionListResponse 是规划版本列表响应。
type PlanningRevisionListResponse struct {
	Records []PlanningRevisionResponse `json:"records"`
	Total   int                        `json:"total"`
}

// PlanningAnalysisResponse 是一轮两阶段分析的结果。
//
// 分析结果以领域类型直接输出：它们是本阶段唯一的字段契约，接口层再复制一份字段会让
// 快照结构与响应结构各自演化。
type PlanningAnalysisResponse struct {
	// Session 是推进到 preview_ready 的规划会话。
	Session PlanningSessionResponse `json:"session"`
	// Revision 是本次追加的方案版本。
	Revision PlanningRevisionResponse `json:"revision"`
	// Messages 是本次追加的两个角色消息。
	Messages []PlanningMessageResponse `json:"messages"`
	// RequirementAnalysis 是通过校验的需求分析。
	RequirementAnalysis domain.RequirementAnalysis `json:"requirement_analysis"`
	// ImplementationPlan 是通过校验的实施方案。
	ImplementationPlan domain.ImplementationPlan `json:"implementation_plan"`
}

// PlanningCreateRequest 是创建规划会话的请求体。
type PlanningCreateRequest struct {
	// ProjectID 是会话所属项目标识，必填。
	ProjectID string `json:"project_id"`
}

// PlanningMessageRequest 是提交用户消息的请求体。
//
// 它只接受正文：发送方、发送时间、序号与角色标识全部由服务端决定。
type PlanningMessageRequest struct {
	// Content 是用户输入原文。
	Content string `json:"content"`
}

// PlanningRunRequest 是运行分析的请求体。
//
// 它可以整体省略：省略时不指定执行节点，由服务端按会话已持久化的绑定决定。
type PlanningRunRequest struct {
	// HostID 是可选执行节点标识，仅在运行环境尚未准备时使用。
	HostID string `json:"host_id"`
}

// PlanningRetryRequest 是显式重试的请求体。
type PlanningRetryRequest struct {
	// Content 是可选的用户补充消息。
	Content string `json:"content"`
	// HostID 是可选执行节点标识。
	HostID string `json:"host_id"`
}

// create 处理 POST /api/v1/planning/sessions。
func planningMessageResponse(message domain.PlanningMessage) PlanningMessageResponse {
	response := PlanningMessageResponse{
		ID:                message.ID.String(),
		PlanningSessionID: message.PlanningSessionID.String(),
		Sequence:          message.Sequence,
		SenderType:        string(message.SenderType),
		Content:           message.Content,
		CreatedAt:         message.CreatedAt,
	}
	if message.RoleID != nil {
		response.RoleID = message.RoleID.String()
	}
	return response
}

// planningRevisionResponse 把规划版本转换为对外表示。
func planningRevisionResponse(revision domain.PlanningRevision) PlanningRevisionResponse {
	return PlanningRevisionResponse{
		ID:                  revision.ID.String(),
		PlanningSessionID:   revision.PlanningSessionID.String(),
		RevisionNumber:      revision.RevisionNumber,
		SnapshotVersion:     revision.SnapshotVersion,
		RequirementAnalysis: revision.RequirementAnalysisJSON,
		ImplementationPlan:  revision.ImplementationPlanJSON,
		ValidationResult:    revision.ValidationResultJSON,
		CreatedAt:           revision.CreatedAt,
	}
}

// planningAnalysisResponse 把两阶段分析结果转换为对外表示。
func planningAnalysisResponse(result app.PlanningAnalysisResult) PlanningAnalysisResponse {
	messages := make([]PlanningMessageResponse, 0, len(result.Messages))
	for _, message := range result.Messages {
		messages = append(messages, planningMessageResponse(message))
	}
	return PlanningAnalysisResponse{
		Session:             planningSessionResponse(result.Session),
		Revision:            planningRevisionResponse(result.Revision),
		Messages:            messages,
		RequirementAnalysis: result.Analysis,
		ImplementationPlan:  result.Plan,
	}
}

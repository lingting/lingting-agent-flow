package httpapi

import (
	"context"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// 需求接口路径。
const (
	// PathRequirement 是单个正式需求路径。
	PathRequirement = PathRequirements + "/" + matchRequirementID
	// PathPlanningSessionConfirm 是方案确认路径。
	PathPlanningSessionConfirm = PathPlanningSessions + "/" + matchSessionID + "/" +
		planningConfirmSegment
	// PathProjectRequirements 是项目下需求集合路径。
	PathProjectRequirements = PathProject + "/" + requirementsSegment
)

// RequirementHandler 提供方案确认与正式需求查询接口。
//
// 它只做协议转换：确认时生成正式需求与任务不接触 SSH、Docker 或 Pi，全部由
// app.RequirementService 在单个事务内完成。
type RequirementHandler struct {
	// service 为空时这些路径任何方法都先返回 503。
	service *app.RequirementService
}

// Confirm 处理方案确认。
//
// @api POST PathPlanningSessionConfirm
//
// 它调用生产 RequirementService.Confirm：校验用户指定的 Revision、在单个事务内生成
// 正式需求与任务并把会话推进为 confirmed。失败时整体回滚，不会留下部分实体。
func (h *RequirementHandler) Confirm(
	ctx context.Context,
	sessionID apikit.Path[string],
	body apikit.Body[ConfirmRequirementRequest],
) (apikit.Created[ConfirmRequirementResponse], error) {
	request := body.Value()
	result, err := h.service.Confirm(ctx, app.ConfirmRequirementRequest{
		PlanningSessionID: sessionID.Value(),
		RevisionID:        request.RevisionID,
		HostID:            request.HostID,
	})
	if err != nil {
		return apikit.Created[ConfirmRequirementResponse]{}, err
	}
	return apikit.NewCreated(ConfirmRequirementResponse{
		Requirement:       requirementResponse(result.Requirement),
		Tasks:             requirementTaskResponses(result.Tasks),
		AdoptedRevisionID: result.AdoptedRevisionID.String(),
	}), nil
}

// Detail 处理需求详情查询。
//
// @api GET PathRequirement
func (h *RequirementHandler) Detail(
	ctx context.Context,
	requirementID apikit.Path[string],
) (apikit.Success[RequirementDetailResponse], error) {
	detail, err := h.service.Detail(ctx, requirementID.Value())
	if err != nil {
		return apikit.Success[RequirementDetailResponse]{}, err
	}
	return apikit.NewSuccess(RequirementDetailResponse{
		Requirement: requirementResponse(detail.Requirement),
		Tasks:       requirementTaskResponses(detail.Tasks),
	}), nil
}

// ListByProject 处理项目需求列表查询。
//
// @api GET PathProjectRequirements
func (h *RequirementHandler) ListByProject(
	ctx context.Context,
	projectID apikit.Path[string],
) (apikit.Success[RequirementListResponse], error) {
	requirements, err := h.service.ListByProject(ctx, projectID.Value())
	if err != nil {
		return apikit.Success[RequirementListResponse]{}, err
	}
	records := make([]RequirementResponse, 0, len(requirements))
	for _, requirement := range requirements {
		records = append(records, requirementResponse(requirement))
	}
	return apikit.NewSuccess(RequirementListResponse{
		Records: records,
		Total:   len(records),
	}), nil
}

// Delete 处理需求逻辑删除。
//
// @api DELETE PathRequirement
//
// 需求与关联任务在同一事务内软删除，执行历史全部保留。接口不自动取消任务：存在执行中
// 任务、结果不确定现场或并发冲突时返回 409，前端必须先让用户显式停止任务。
func (h *RequirementHandler) Delete(
	ctx context.Context,
	requirementID apikit.Path[string],
) (apikit.Success[DeleteRequirementResponse], error) {
	result, err := h.service.Delete(ctx, requirementID.Value())
	if err != nil {
		return apikit.Success[DeleteRequirementResponse]{}, err
	}
	return apikit.NewSuccess(DeleteRequirementResponse{
		RequirementID:    result.Requirement.ID.String(),
		DeletedTaskCount: result.DeletedTaskCount,
		DeletedAt:        result.DeletedAt,
	}), nil
}

// Availability 报告需求接口的依赖可用性。
func (h *RequirementHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.service != nil,
		Message:   "需求服务未初始化",
	}
}

package httpapi

import (
	"context"
	"errors"
	"strings"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/domain"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// 规划接口路径。
const (
	// PathPlanningSession 是单个规划会话路径。
	PathPlanningSession = PathPlanningSessions + "/" + matchSessionID
	// PathPlanningMessages 是规划会话消息路径。
	PathPlanningMessages = PathPlanningSession + "/" + planningMessagesSegment
	// PathPlanningRevisions 是规划会话方案版本路径。
	PathPlanningRevisions = PathPlanningSession + "/" + planningRevisionsSegment
	// PathPlanningAbandon 是放弃规划动作路径。
	PathPlanningAbandon = PathPlanningSession + "/" + planningAbandonSegment
	// PathPlanningAnalysis 是两阶段分析动作路径。
	PathPlanningAnalysis = PathPlanningSession + "/" + planningAnalysisSegment
	// PathPlanningRetry 是显式重试两阶段分析动作路径。
	PathPlanningRetry = PathPlanningAnalysis + "/" + retrySegment
	// PathPlanningRuntime 是规划运行时现场核验路径。
	PathPlanningRuntime = PathPlanningSession + "/" + planningRuntimeSegment
	// PathPlanningPrepare 是准备规划运行环境路径。
	PathPlanningPrepare = PathPlanningRuntime + "/" + planningPrepareSegment
	// PathPlanningRelease 是释放规划运行环境路径。
	PathPlanningRelease = PathPlanningRuntime + "/" + planningReleaseSegment
)

// PlanningSessionQuery 是规划会话列表的筛选参数。
type PlanningSessionQuery struct {
	// ProjectID 是会话所属项目标识，必填。
	ProjectID string `query:"project_id"`
}

// PlanningSessionListResponse 是规划会话列表响应。
type PlanningSessionListResponse struct {
	Records []PlanningSessionResponse `json:"records"`
	Total   int                       `json:"total"`
}

// PlanningMessageSubmitResponse 是提交用户消息后的会话状态与本次追加的消息。
//
// `message` 缺省表示本轮没有追加消息：会话状态仍以 `session` 为准。
type PlanningMessageSubmitResponse struct {
	Session PlanningSessionResponse  `json:"session"`
	Message *PlanningMessageResponse `json:"message,omitempty"`
}

// PlanningSessionHandler 提供规划会话业务的类型化接口。
//
// 它只做协议转换：会话状态、消息序号与执行占用全部由 app.PlanningSessionService 与
// domain 决定。
type PlanningSessionHandler struct {
	// sessions 为空时这些路径任何方法都先返回 503。
	sessions *app.PlanningSessionService
}

// List 处理规划会话集合查询。
//
// @api GET PathPlanningSessions
func (h *PlanningSessionHandler) List(
	ctx context.Context,
	query apikit.Query[PlanningSessionQuery],
) (apikit.Success[PlanningSessionListResponse], error) {
	projectID := strings.TrimSpace(query.Value().ProjectID)
	if projectID == "" {
		return apikit.Success[PlanningSessionListResponse]{},
			apikit.InvalidRequest("查询参数 project_id 不能为空")
	}
	sessions, err := h.sessions.ListByProject(ctx, projectID)
	if err != nil {
		return apikit.Success[PlanningSessionListResponse]{}, err
	}
	records := make([]PlanningSessionResponse, 0, len(sessions))
	for _, session := range sessions {
		records = append(records, planningSessionResponse(session))
	}
	return apikit.NewSuccess(PlanningSessionListResponse{
		Records: records,
		Total:   len(records),
	}), nil
}

// Create 处理规划会话创建。
//
// @api POST PathPlanningSessions
func (h *PlanningSessionHandler) Create(
	ctx context.Context,
	body apikit.Body[PlanningCreateRequest],
) (apikit.Created[PlanningSessionDetailResponse], error) {
	session, err := h.sessions.Create(ctx, app.CreatePlanningSessionRequest{
		ProjectID: body.Value().ProjectID,
	})
	if err != nil {
		return apikit.Created[PlanningSessionDetailResponse]{}, err
	}
	return apikit.NewCreated(PlanningSessionDetailResponse{
		Session: planningSessionResponse(session),
	}), nil
}

// Detail 处理单个规划会话查询。
//
// @api GET PathPlanningSession
func (h *PlanningSessionHandler) Detail(
	ctx context.Context,
	sessionID apikit.Path[string],
) (apikit.Success[PlanningSessionDetailResponse], error) {
	session, err := h.sessions.Get(ctx, sessionID.Value())
	if err != nil {
		return apikit.Success[PlanningSessionDetailResponse]{}, err
	}
	return apikit.NewSuccess(PlanningSessionDetailResponse{
		Session: planningSessionResponse(session),
	}), nil
}

// ListMessages 处理规划会话消息列表查询。
//
// @api GET PathPlanningMessages
func (h *PlanningSessionHandler) ListMessages(
	ctx context.Context,
	sessionID apikit.Path[string],
) (apikit.Success[PlanningMessageListResponse], error) {
	messages, err := h.sessions.Messages(ctx, sessionID.Value())
	if err != nil {
		return apikit.Success[PlanningMessageListResponse]{}, err
	}
	records := make([]PlanningMessageResponse, 0, len(messages))
	for _, message := range messages {
		records = append(records, planningMessageResponse(message))
	}
	return apikit.NewSuccess(PlanningMessageListResponse{
		Records: records,
		Total:   len(records),
	}), nil
}

// SubmitMessage 处理用户消息提交。
//
// @api POST PathPlanningMessages
//
// 它只追加用户消息并启动一轮分析（active / preview_ready → analyzing）。模型调用不在
// 这里发生：两阶段分析由 analysis 接口显式触发。
func (h *PlanningSessionHandler) SubmitMessage(
	ctx context.Context,
	sessionID apikit.Path[string],
	body apikit.Body[PlanningMessageRequest],
) (apikit.Created[PlanningMessageSubmitResponse], error) {
	start, err := h.sessions.SubmitMessage(ctx, sessionID.Value(), app.SubmitPlanningMessageRequest{
		Content: body.Value().Content,
	})
	if err != nil {
		return apikit.Created[PlanningMessageSubmitResponse]{}, err
	}
	response := PlanningMessageSubmitResponse{
		Session: planningSessionResponse(start.Session),
	}
	if start.Message != nil {
		message := planningMessageResponse(*start.Message)
		response.Message = &message
	}
	return apikit.NewCreated(response), nil
}

// ListRevisions 处理规划会话方案版本列表查询。
//
// @api GET PathPlanningRevisions
func (h *PlanningSessionHandler) ListRevisions(
	ctx context.Context,
	sessionID apikit.Path[string],
) (apikit.Success[PlanningRevisionListResponse], error) {
	revisions, err := h.sessions.Revisions(ctx, sessionID.Value())
	if err != nil {
		return apikit.Success[PlanningRevisionListResponse]{}, err
	}
	records := make([]PlanningRevisionResponse, 0, len(revisions))
	for _, revision := range revisions {
		records = append(records, planningRevisionResponse(revision))
	}
	return apikit.NewSuccess(PlanningRevisionListResponse{
		Records: records,
		Total:   len(records),
	}), nil
}

// Abandon 处理放弃规划。
//
// @api POST PathPlanningAbandon
func (h *PlanningSessionHandler) Abandon(
	ctx context.Context,
	sessionID apikit.Path[string],
) (apikit.Success[PlanningSessionDetailResponse], error) {
	session, err := h.sessions.Abandon(ctx, sessionID.Value())
	if err != nil {
		return apikit.Success[PlanningSessionDetailResponse]{}, err
	}
	return apikit.NewSuccess(PlanningSessionDetailResponse{
		Session: planningSessionResponse(session),
	}), nil
}

// Availability 报告规划会话接口的依赖可用性。
func (h *PlanningSessionHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.sessions != nil,
		Message:   "规划会话服务未初始化",
	}
}

// PlanningAnalysisHandler 提供两阶段分析的显式触发接口。
//
// 模型调用只在容器内真实执行：没有远程能力时不得产出"看起来成功"的分析。
type PlanningAnalysisHandler struct {
	// sessions 提供会话状态推进与执行占用，为空时这些路径任何方法都先返回 503。
	sessions *app.PlanningSessionService
	// analysis 是两阶段分析编排，为空时这些路径任何方法都先返回 503。
	analysis *app.PlanningAnalysisService
}

// Analyze 处理一轮两阶段分析。
//
// @api POST PathPlanningAnalysis
//
// 它在请求内同步执行两个阶段：占用由数据库条件更新完成，因此并发请求只会有一个真正
// 开始模型调用，其余返回 409。
func (h *PlanningAnalysisHandler) Analyze(
	ctx context.Context,
	sessionID apikit.Path[string],
	body apikit.OptionalBody[PlanningRunRequest],
) (apikit.Success[PlanningAnalysisResponse], error) {
	result, err := h.analysis.Analyze(ctx, app.RunPlanningAnalysisRequest{
		PlanningSessionID: sessionID.Value(),
		HostID:            strings.TrimSpace(body.Value().HostID),
	})
	if err != nil {
		return apikit.Success[PlanningAnalysisResponse]{}, planningFailure(err)
	}
	return apikit.NewSuccess(planningAnalysisResponse(result)), nil
}

// RetryAnalysis 处理显式重试一轮两阶段分析。
//
// @api POST PathPlanningRetry
//
// 重试是显式动作：先由规划会话服务把会话推进回 analyzing 并在同一个事务内取得本轮
// 分析占用（可选附带补充消息），再执行一轮完整的两阶段分析。执行权始终由数据库条件
// 更新给出，不接受状态覆盖。
func (h *PlanningAnalysisHandler) RetryAnalysis(
	ctx context.Context,
	sessionID apikit.Path[string],
	body apikit.OptionalBody[PlanningRetryRequest],
) (apikit.Success[PlanningAnalysisResponse], error) {
	request := body.Value()
	start, err := h.sessions.RetryAnalysis(
		ctx,
		sessionID.Value(),
		app.RetryPlanningAnalysisRequest{Content: request.Content},
	)
	if err != nil {
		return apikit.Success[PlanningAnalysisResponse]{}, err
	}
	result, err := h.analysis.Analyze(ctx, app.RunPlanningAnalysisRequest{
		PlanningSessionID: sessionID.Value(),
		HostID:            strings.TrimSpace(request.HostID),
		ClaimID:           start.ClaimID,
	})
	if err != nil {
		return apikit.Success[PlanningAnalysisResponse]{}, planningFailure(err)
	}
	return apikit.NewSuccess(planningAnalysisResponse(result)), nil
}

// planningFailure 把两阶段分析的真实失败收敛为可对外说明的错误。
//
// 分析已经真实执行但没有可用结论时，底层摘要可能包含完整提示词与远程输出片段：未持久化
// 类错误按领域规则脱敏并裁剪后再作为响应文案。错误码与状态码仍由结论类型给出，接口只
// 决定同一错误码下的说明文本，不自选状态码。
func planningFailure(err error) error {
	if !errors.Is(err, app.ErrPlanningAnalysisNotPersisted) &&
		!errors.Is(err, app.ErrPlanningRuntimeNotPersisted) {
		return err
	}
	message := domain.ClipFeedbackText(
		strings.TrimSpace(err.Error()),
		domain.MaxFeedbackReason,
	)
	return apikit.NotPersisted(message, nil)
}

// Availability 报告两阶段分析接口的依赖可用性。
//
// 分析只需要分析服务；重试还要先推进会话状态。一个 Handler 只能有一条可用性文案，
// 因此按请求链路上先用到的那一个报出：分析服务缺失先说分析服务，其次才是会话服务。
func (h *PlanningAnalysisHandler) Availability() apikit.Availability {
	switch {
	case h.analysis == nil:
		return apikit.Unavailable("规划分析服务未初始化")
	case h.sessions == nil:
		return apikit.Unavailable("规划会话服务未初始化")
	default:
		return apikit.Available()
	}
}

// PlanningRuntimeHandler 提供规划运行时的现场核验与两个显式动作接口。
//
// 现场核验、准备与释放全部调用生产 PlanningRuntimeService：接口返回的事实与生产服务
// 完全一致，不存在"接口说资源还在、服务却认为已经释放"的第二套判断。
type PlanningRuntimeHandler struct {
	// sessions 提供会话已持久化的绑定，为空时这些路径任何方法都先返回 503。
	sessions *app.PlanningSessionService
	// runtime 是规划运行时服务，为空时这些路径任何方法都先返回 503。
	runtime *app.PlanningRuntimeService
}

// Inspect 处理规划运行时现场核验。
//
// @api GET PathPlanningRuntime
//
// 它只读核验远端现场，不创建、启动、停止或删除任何规划资源；现场与数据库绑定不一致
// 时如实返回冲突错误，且不改写数据库中的绑定。
func (h *PlanningRuntimeHandler) Inspect(
	ctx context.Context,
	sessionID apikit.Path[string],
) (apikit.Success[PlanningRuntimeInspectionResponse], error) {
	inspection, err := h.runtime.InspectPlanningRuntime(
		ctx,
		app.InspectPlanningRuntimeRequest{PlanningSessionID: sessionID.Value()},
	)
	if err != nil {
		return apikit.Success[PlanningRuntimeInspectionResponse]{}, err
	}
	return apikit.NewSuccess(planningInspectionResponse(inspection)), nil
}

// Prepare 处理规划运行环境准备。
//
// @api POST PathPlanningPrepare
//
// 已登记的规划容器与快照卷按既有策略核验并复用，容器已确认退出时重新启动同一个容器；
// 容器或卷与记录不一致时失败关闭，不会创建替代资源。
func (h *PlanningRuntimeHandler) Prepare(
	ctx context.Context,
	sessionID apikit.Path[string],
	body apikit.OptionalBody[PlanningPrepareRequest],
) (apikit.Success[PlanningRuntimeDetailResponse], error) {
	hostID, err := h.resolvePrepareHost(ctx, sessionID.Value(), body.Value().HostID)
	if err != nil {
		return apikit.Success[PlanningRuntimeDetailResponse]{}, err
	}
	detail, err := h.runtime.Prepare(ctx, app.PreparePlanningRuntimeRequest{
		PlanningSessionID: sessionID.Value(),
		HostID:            hostID,
	})
	if err != nil {
		return apikit.Success[PlanningRuntimeDetailResponse]{}, err
	}
	return apikit.NewSuccess(planningRuntimeDetailResponse(detail)), nil
}

// Release 处理规划运行环境释放。
//
// @api POST PathPlanningRelease
//
// 它只删除本会话登记并核验归属的容器与快照卷，释放完成后清空绑定。
func (h *PlanningRuntimeHandler) Release(
	ctx context.Context,
	sessionID apikit.Path[string],
) (apikit.Success[PlanningRuntimeReleaseResponse], error) {
	result, err := h.runtime.Release(ctx, app.ReleasePlanningRuntimeRequest{
		PlanningSessionID: sessionID.Value(),
	})
	if err != nil {
		return apikit.Success[PlanningRuntimeReleaseResponse]{}, err
	}
	return apikit.NewSuccess(PlanningRuntimeReleaseResponse{
		Session:           planningSessionResponse(result.Session),
		ContainerReleased: result.ContainerReleased,
		SnapshotReleased:  result.SnapshotReleased,
	}), nil
}

// Availability 报告规划运行时接口的依赖可用性。
func (h *PlanningRuntimeHandler) Availability() apikit.Availability {
	switch {
	case h.runtime == nil:
		return apikit.Unavailable("规划运行时服务未初始化")
	case h.sessions == nil:
		return apikit.Unavailable("规划会话服务未初始化")
	default:
		return apikit.Available()
	}
}

// resolvePrepareHost 解析本次准备使用的执行节点标识。
//
// 显式给出的标识优先：是否与会话已绑定的节点一致由生产服务判定，接口层不重复这套
// 规则。未给出时取会话已持久化的绑定，因此进程重启后的恢复不需要调用方重新指定节点。
func (h *PlanningRuntimeHandler) resolvePrepareHost(
	ctx context.Context,
	sessionID string,
	explicit string,
) (string, error) {
	hostID := strings.TrimSpace(explicit)
	if hostID != "" {
		return hostID, nil
	}
	session, err := h.sessions.Get(ctx, sessionID)
	if err != nil {
		return "", err
	}
	if session.HostID == nil {
		return "", errors.Join(
			app.ErrPlanningRuntimeInvalidInput,
			errors.New("规划会话尚未绑定执行节点，准备运行环境必须显式指定 host_id"),
		)
	}
	return session.HostID.String(), nil
}

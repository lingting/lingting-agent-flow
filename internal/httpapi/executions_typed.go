package httpapi

import (
	"context"
	"errors"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// 执行记录只读接口路径。
//
// 路径统一挂在任务下：执行记录永远属于某条任务链，独立顶层路径会让调用方以为可以
// 跨任务查询。
const (
	// PathTaskSession 是任务下单个会话详情路径。
	PathTaskSession = PathTasks + "/" + matchTaskID + "/" + sessionsSegment + "/" + matchSessionID
	// PathTaskSteps 是任务下步骤集合路径。
	PathTaskSteps = PathTasks + "/" + matchTaskID + "/" + stepsSegment
	// PathStepAttempts 是步骤下尝试集合路径。
	PathStepAttempts = PathTaskSteps + "/" + matchStepID + "/" + attemptsSegment
	// PathAttemptSessions 是尝试下会话集合路径。
	PathAttemptSessions = PathStepAttempts + "/" + matchAttemptID + "/" + sessionsSegment
	// PathStepValidations 是步骤下验证历史路径。
	PathStepValidations = PathTaskSteps + "/" + matchStepID + "/" + validationsSegment
	// PathValidationFeedback 是验证记录下的失败反馈路径。
	PathValidationFeedback = PathStepValidations + "/" + matchRunID + "/" + feedbackSegment
)

// ExecutionPageQuery 是执行记录列表的分页与筛选参数。
//
// 字段是指针，用来区分"未提供"与"提供了 0"：前者取默认值，后者按参数错误拒绝。
type ExecutionPageQuery struct {
	// Current 是页号，缺省为 1。
	Current *int `query:"current"`
	// Size 是页大小，缺省为服务端默认页大小。
	Size *int `query:"size"`
	// Statuses 是状态筛选，支持重复参数与逗号分隔两种写法。
	Statuses []string `query:"status"`
}

// ExecutionRecordHandler 提供执行记录的类型化只读接口。
//
// 它只做协议转换与分页参数校验：步骤、尝试、会话与验证记录全部由
// app.ExecutionRecordService 从持久化事实读出，这里不推导执行结论、不补默认状态。
type ExecutionRecordHandler struct {
	// records 为空时这些路径任何方法都先返回 503。
	records *app.ExecutionRecordService
}

// ListSteps 处理任务下的步骤列表。
//
// @api GET PathTaskSteps
func (h *ExecutionRecordHandler) ListSteps(
	ctx context.Context,
	taskID apikit.Path[string],
	query apikit.Query[ExecutionPageQuery],
) (apikit.Success[StepListResponse], error) {
	request, err := pageRequest(query.Value())
	if err != nil {
		return apikit.Success[StepListResponse]{}, err
	}
	page, err := h.records.ListSteps(ctx, taskID.Value(), request)
	if err != nil {
		return apikit.Success[StepListResponse]{}, err
	}
	records := make([]StepResponse, 0, len(page.Steps))
	for _, step := range page.Steps {
		records = append(records, stepResponse(step))
	}
	return apikit.NewSuccess(StepListResponse{
		Records: records,
		Total:   page.Total,
		Current: request.Current,
		Size:    request.Size,
	}), nil
}

// ListAttempts 处理步骤下的尝试列表。
//
// @api GET PathStepAttempts
func (h *ExecutionRecordHandler) ListAttempts(
	ctx context.Context,
	taskID apikit.Path[string],
	stepID apikit.Path[string],
	query apikit.Query[ExecutionPageQuery],
) (apikit.Success[AttemptListResponse], error) {
	request, err := pageRequest(query.Value())
	if err != nil {
		return apikit.Success[AttemptListResponse]{}, err
	}
	page, err := h.records.ListAttempts(ctx, taskID.Value(), stepID.Value(), request)
	if err != nil {
		return apikit.Success[AttemptListResponse]{}, err
	}
	records := make([]AttemptResponse, 0, len(page.Attempts))
	for _, attempt := range page.Attempts {
		records = append(records, attemptResponse(attempt))
	}
	return apikit.NewSuccess(AttemptListResponse{
		Records: records,
		Total:   page.Total,
		Current: request.Current,
		Size:    request.Size,
	}), nil
}

// ListSessions 处理尝试下的会话列表。
//
// @api GET PathAttemptSessions
func (h *ExecutionRecordHandler) ListSessions(
	ctx context.Context,
	taskID apikit.Path[string],
	stepID apikit.Path[string],
	attemptID apikit.Path[string],
	query apikit.Query[ExecutionPageQuery],
) (apikit.Success[SessionListResponse], error) {
	request, err := pageRequest(query.Value())
	if err != nil {
		return apikit.Success[SessionListResponse]{}, err
	}
	page, err := h.records.ListSessions(
		ctx,
		taskID.Value(),
		stepID.Value(),
		attemptID.Value(),
		request,
	)
	if err != nil {
		return apikit.Success[SessionListResponse]{}, err
	}
	records := make([]SessionResponse, 0, len(page.Sessions))
	for _, session := range page.Sessions {
		records = append(records, sessionResponse(session))
	}
	return apikit.NewSuccess(SessionListResponse{
		Records: records,
		Total:   page.Total,
		Current: request.Current,
		Size:    request.Size,
	}), nil
}

// GetSession 处理任务下的会话详情。
//
// @api GET PathTaskSession
func (h *ExecutionRecordHandler) GetSession(
	ctx context.Context,
	taskID apikit.Path[string],
	sessionID apikit.Path[string],
) (apikit.Success[SessionResponse], error) {
	session, err := h.records.GetSession(ctx, taskID.Value(), sessionID.Value())
	if err != nil {
		return apikit.Success[SessionResponse]{}, err
	}
	return apikit.NewSuccess(sessionResponse(session)), nil
}

// ListValidations 处理步骤下的验证历史。
//
// @api GET PathStepValidations
//
// 历史记录只追加不覆盖：`records` 按创建时间升序，`latest` 取最后一条，`state` 是服务端
// 从最新记录派生出的验证状态。
func (h *ExecutionRecordHandler) ListValidations(
	ctx context.Context,
	taskID apikit.Path[string],
	stepID apikit.Path[string],
) (apikit.Success[ValidationHistoryResponse], error) {
	history, err := h.records.ListValidations(ctx, taskID.Value(), stepID.Value())
	if err != nil {
		return apikit.Success[ValidationHistoryResponse]{}, err
	}
	response := ValidationHistoryResponse{
		StepID:  history.StepID.String(),
		State:   string(history.State),
		Records: make([]ValidationRunResponse, 0, len(history.Entries)),
		Total:   len(history.Entries),
	}
	for _, entry := range history.Entries {
		response.Records = append(response.Records, validationRunResponse(entry))
	}
	if len(response.Records) > 0 {
		latest := response.Records[len(response.Records)-1]
		response.Latest = &latest
	}
	return apikit.NewSuccess(response), nil
}

// GetValidationFeedback 处理验证失败反馈查询。
//
// @api GET PathValidationFeedback
//
// 只读：不创建反馈、不发起 Agent 调用、不执行检查命令。没有反馈时返回 404，而不是返回
// 一个空反馈对象——空反馈会让调用方误以为"上一轮验证没有失败"。
func (h *ExecutionRecordHandler) GetValidationFeedback(
	ctx context.Context,
	taskID apikit.Path[string],
	stepID apikit.Path[string],
	runID apikit.Path[string],
) (apikit.Success[ValidationFailureFeedbackResponse], error) {
	feedback, err := h.records.GetValidationFailureFeedback(
		ctx,
		taskID.Value(),
		stepID.Value(),
		runID.Value(),
	)
	if err != nil {
		return apikit.Success[ValidationFailureFeedbackResponse]{}, err
	}
	return apikit.NewSuccess(validationFailureFeedbackResponse(feedback)), nil
}

// Availability 报告执行记录接口的依赖可用性。
//
// 依赖缺失时这些路径上任何方法都先返回 503，且文案由 Handler 自己给出。
func (h *ExecutionRecordHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.records != nil,
		Message:   "执行记录服务未初始化",
	}
}

// pageRequest 把查询参数转换为应用层分页请求。
//
// 缺省值属于接口语义（`current` 缺省为 1、`size` 缺省为服务端默认页大小），因此在这里
// 补齐；范围校验与文案同样留在这里：适配层只负责"能不能解析成整数"。
func pageRequest(query ExecutionPageQuery) (app.ExecutionPageRequest, error) {
	request := app.ExecutionPageRequest{
		Current:  1,
		Size:     app.DefaultTaskPageSize,
		Statuses: query.Statuses,
	}
	if query.Current != nil {
		if *query.Current <= 0 {
			return app.ExecutionPageRequest{}, errors.Join(
				app.ErrExecutionRecordInvalidInput,
				errors.New("分页参数 current 必须是大于 0 的整数"),
			)
		}
		request.Current = *query.Current
	}
	if query.Size != nil {
		if *query.Size <= 0 {
			return app.ExecutionPageRequest{}, errors.Join(
				app.ErrExecutionRecordInvalidInput,
				errors.New("分页参数 size 必须是大于 0 的整数"),
			)
		}
		request.Size = *query.Size
	}
	return request, nil
}

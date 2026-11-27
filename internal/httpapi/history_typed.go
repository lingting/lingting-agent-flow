package httpapi

import (
	"context"
	"errors"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// PathTaskEvents 是任务事件时间线路径。
//
// 实时流是另一条路径（`/events/stream`），由 apikit 的 SSE 适配层承担；本接口只读已
// 持久化事件的分页结果。
const PathTaskEvents = PathTasks + "/" + matchTaskID + "/" + eventsSegment

// PathTaskStepRepairCycles 是步骤修复周期历史路径。
const PathTaskStepRepairCycles = PathTaskSteps + "/" + matchStepID + "/" + repairCyclesSegment

// EventTimelineQuery 是事件时间线的筛选与分页参数。
//
// 分页使用 `size` / `offset` 而不是页号：事件按时间顺序追加，位置语义比页号更稳定。
// 字段是指针，用来区分"未提供"与"提供了 0"：前者取默认值，后者按参数错误拒绝。
type EventTimelineQuery struct {
	// Types 是事件类型筛选，支持重复参数与逗号分隔两种写法。
	Types []string `query:"type"`
	// Size 是本页条数，缺省为服务端默认页大小。
	Size *int `query:"size"`
	// Offset 是本页起始位置，缺省为 0。
	Offset *int `query:"offset"`
}

// HistoryHandler 提供历史只读查询的类型化接口。
//
// 它只做协议转换与参数校验：事件读取与安全摘要由 app.HistoryQueryService 承担。
type HistoryHandler struct {
	// history 为空时该路径任何方法都先返回 503。
	history *app.HistoryQueryService
}

// ListEvents 处理任务事件时间线查询。
//
// @api GET PathTaskEvents
func (h *HistoryHandler) ListEvents(
	ctx context.Context,
	taskID apikit.Path[string],
	query apikit.Query[EventTimelineQuery],
) (apikit.Success[EventTimelineResponse], error) {
	request, err := timelineRequest(query.Value())
	if err != nil {
		return apikit.Success[EventTimelineResponse]{}, err
	}
	page, err := h.history.ListTaskEvents(ctx, taskID.Value(), request)
	if err != nil {
		return apikit.Success[EventTimelineResponse]{}, err
	}
	records := make([]EventResponse, 0, len(page.Events))
	for _, summary := range page.Events {
		records = append(records, eventResponse(summary))
	}
	return apikit.NewSuccess(EventTimelineResponse{
		TaskID:        taskID.Value(),
		Records:       records,
		Total:         page.Total,
		Size:          page.Limit,
		Offset:        page.Offset,
		LatestEventID: page.LatestEventID,
	}), nil
}

// ListRepairCycles 处理步骤下的修复周期历史查询。
//
// @api GET PathTaskStepRepairCycles
//
// 始终返回全部已登记的周期（按序号升序），不分页：周期数量只由显式开启动作产生，
// 天然很小，分页只会让"到底开过几次"更难读。
func (h *HistoryHandler) ListRepairCycles(
	ctx context.Context,
	taskID apikit.Path[string],
	stepID apikit.Path[string],
) (apikit.Success[RepairCycleHistoryResponse], error) {
	history, err := h.history.ListStepRepairCycles(ctx, taskID.Value(), stepID.Value())
	if err != nil {
		return apikit.Success[RepairCycleHistoryResponse]{}, err
	}
	records := make([]RepairCycleResponse, 0, len(history.Cycles))
	for _, cycle := range history.Cycles {
		records = append(records, repairCycleResponse(cycle))
	}
	return apikit.NewSuccess(RepairCycleHistoryResponse{
		TaskID:  history.TaskID.String(),
		StepID:  history.StepID.String(),
		Records: records,
		Total:   len(records),
	}), nil
}

// Availability 报告历史查询接口的依赖可用性。
//
// 依赖缺失时该路径上任何方法都先返回 503，且文案由 Handler 自己给出。
func (h *HistoryHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.history != nil,
		Message:   "历史查询服务未初始化",
	}
}

// timelineRequest 把查询参数转换为应用层请求。
//
// 缺省值属于接口语义（未提供 `size` 时取服务端默认页大小），因此在这里补齐；范围校验
// 与文案同样留在这里：适配层只负责"能不能解析成整数"。
func timelineRequest(query EventTimelineQuery) (app.EventTimelineRequest, error) {
	request := app.EventTimelineRequest{
		Types:  query.Types,
		Limit:  app.DefaultTaskPageSize,
		Offset: 0,
	}
	if query.Size != nil {
		if *query.Size <= 0 {
			return app.EventTimelineRequest{}, errors.Join(
				app.ErrHistoryInvalidInput,
				errors.New("分页参数 size 必须是大于 0 的整数"),
			)
		}
		request.Limit = *query.Size
	}
	if query.Offset != nil {
		if *query.Offset < 0 {
			return app.EventTimelineRequest{}, errors.Join(
				app.ErrHistoryInvalidInput,
				errors.New("分页参数 offset 必须是不小于 0 的整数"),
			)
		}
		request.Offset = *query.Offset
	}
	return request, nil
}

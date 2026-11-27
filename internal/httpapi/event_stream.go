package httpapi

import (
	"context"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// eventStreamSegment 是任务事件实时流的路径段。
const eventStreamSegment = "stream"

// PathTaskEventStream 是任务事件实时流路径。
//
// 它只推送已经持久化的事件：读取入口是 app.HistoryQueryService，对外字段复用
// EventResponse，因此原始 payload、内部路径与凭据仍按历史查询的安全边界处理。
const PathTaskEventStream = PathTasks + "/" + matchTaskID + "/" + eventsSegment + "/" +
	eventStreamSegment

// EventStreamHandler 提供任务事件的只读实时流。
//
// 它只提供数据源：连接、响应头、心跳、轮询、游标与关闭信号由 apikit 的 SSE 适配层承担，
// 处理器不写响应，也不追加事件或改变执行结果。
type EventStreamHandler struct {
	// history 是事件读取入口，为空时该路径任何方法都先返回 503。
	history *app.HistoryQueryService
}

// StreamTaskEvents 处理任务事件实时流。
//
// @api GET PathTaskEventStream
func (h *EventStreamHandler) StreamTaskEvents(
	ctx context.Context,
	taskID apikit.Path[string],
) (apikit.EventStream[EventResponse], error) {
	return apikit.NewEventStream[EventResponse](taskEventStream{
		history: h.history,
		taskID:  taskID.Value(),
	}), nil
}

// Availability 报告事件流接口的依赖可用性。
//
// 依赖缺失时该路径上任何方法都先返回 503，且文案由 Handler 自己给出。
func (h *EventStreamHandler) Availability() apikit.Availability {
	return apikit.Availability{
		Available: h.history != nil,
		Message:   "历史查询服务未初始化",
	}
}

// taskEventStream 是任务事件实时流的数据源。
//
// 它只做协议无关的读取：Latest 同时是"开始流之前的归属校验"，After 按游标取增量。
type taskEventStream struct {
	history *app.HistoryQueryService
	taskID  string
}

// Latest 返回该任务当前最新的已持久化事件标识。
func (s taskEventStream) Latest(ctx context.Context) (int64, error) {
	return s.history.LatestTaskEventID(ctx, s.taskID)
}

// After 返回游标之后的事件批次。
func (s taskEventStream) After(
	ctx context.Context,
	cursor int64,
) (apikit.EventBatch[EventResponse], error) {
	batch, err := s.history.ListTaskEventsAfter(ctx, s.taskID, app.TaskEventStreamRequest{
		AfterID: cursor,
	})
	if err != nil {
		return apikit.EventBatch[EventResponse]{}, err
	}
	events := make([]apikit.Event[EventResponse], 0, len(batch.Events))
	for _, summary := range batch.Events {
		events = append(events, apikit.Event[EventResponse]{
			ID:      summary.Event.ID,
			Payload: eventResponse(summary),
		})
	}
	return apikit.EventBatch[EventResponse]{
		Cursor: batch.Cursor,
		Events: events,
	}, nil
}

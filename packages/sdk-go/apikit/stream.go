package apikit

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// SSE 协议常量。
const (
	// lastEventIDHeader 是 SSE 标准的断线恢复游标请求头。
	//
	// 浏览器自动重连时会回传上一次收到的 `id`；本项目自己管理重连（连接前先确定游标），
	// 因此同时接受查询参数 last_event_id，两者语义相同。
	lastEventIDHeader = "Last-Event-ID"
	// lastEventIDQuery 是显式传入游标的查询参数名。
	lastEventIDQuery = "last_event_id"
	// streamPollInterval 是增量读取已持久化事件的周期。
	//
	// 它只决定"新事件最晚多久送达"，不决定事件是否丢失：每轮都按游标读取，因此周期与
	// 丢失无关，只与延迟有关。取值偏保守，避免为一个只读通道制造负载。
	streamPollInterval = time.Second
	// streamHeartbeatInterval 是空闲心跳注释的间隔。
	//
	// 心跳不携带业务数据，只让中间层知道连接仍然活着；缺少心跳时，空闲连接会被代理或
	// 操作系统静默切断，客户端只能看到连接消失而无法判断原因。
	streamHeartbeatInterval = 15 * time.Second
	// streamHeartbeatFrame 是心跳帧内容（SSE 注释行）。
	streamHeartbeatFrame = ": ping\n\n"
)

// EventSource 是流式响应的数据源。
//
// Handler 只负责提供数据，不接触连接：Flusher、响应头、心跳、轮询、游标解析与关闭信号
// 全部由适配层承担。游标是单调递增的事件标识，0 表示"从最早的事件开始"。
type EventSource[T any] interface {
	// Latest 返回当前最新事件标识，用于无游标时的起点与越界校验。
	//
	// 它同时承担"这条流是否允许建立"的校验职责：目标不存在或归属不符必须在这里返回
	// 错误——响应头一旦写出，就只剩断连一种错误表达方式。
	Latest(ctx context.Context) (int64, error)
	// After 返回游标之后的事件批次。
	//
	// 没有新事件时返回空批次；Cursor 是本批推进后的游标，没有新事件时等于入参。
	After(ctx context.Context, cursor int64) (EventBatch[T], error)
}

// EventBatch 是一次增量读取的结果。
type EventBatch[T any] struct {
	// Cursor 是本批推进后的游标；没有新事件时等于请求的游标。
	//
	// 适配层只在整批全部写出成功后用它推进游标，否则未送达的事件会被跳过。
	Cursor int64
	// Events 按事件标识升序排列，与游标所属的单调序列一致。
	Events []Event[T]
}

// Event 是一条待推送的事件。
type Event[T any] struct {
	// ID 是事件标识，写成 SSE 帧的 id 字段（浏览器重连时回传为 Last-Event-ID）。
	ID int64
	// Payload 是单帧 data 的 JSON 载荷。
	Payload T
}

// EventStream 是 SSE 成功响应：T 是单帧 data 的 JSON 载荷类型。
//
// 它不暴露 http.ResponseWriter：Handler 只提供 EventSource，协议细节由适配层承担。
type EventStream[T any] struct {
	source EventSource[T]
}

// NewEventStream 构造流式响应。
func NewEventStream[T any](source EventSource[T]) EventStream[T] {
	return EventStream[T]{source: source}
}

// StatusCode 返回 200。
//
// 事件流的成功状态在建立连接时写出一次，之后只推送事件帧，不再有第二个状态码。
func (EventStream[T]) StatusCode() int {
	return http.StatusOK
}

// Payload 返回 nil：流式响应没有一次性响应体，帧由适配层逐条写出。
func (EventStream[T]) Payload() any {
	return nil
}

// pushStream 把连接交给 SSE 适配层。
func (s EventStream[T]) pushStream(
	w http.ResponseWriter,
	r *http.Request,
	opts Options,
	routeID string,
) {
	serveEventStream(w, r, opts, routeID, s.source)
}

// streamResponse 是流式响应的内部接口。
//
// 它不导出：只有本包内的响应类型能实现，因此"是否流式"不能被包外类型伪造。
type streamResponse interface {
	Response
	pushStream(w http.ResponseWriter, r *http.Request, opts Options, routeID string)
}

// serveEventStream 写出流式响应并持续推送事件，直到连接或服务结束。
//
// 全部可以在写响应头之前判定的错误（流式能力、游标、归属）都在这里给出普通 JSON 错误
// 响应；写头之后只剩断连一种表达方式。
func serveEventStream[T any](
	w http.ResponseWriter,
	r *http.Request,
	opts Options,
	routeID string,
	source EventSource[T],
) {
	logger := opts.logger()
	flusher, ok := w.(http.Flusher)
	if !ok {
		// 不支持流式刷新的连接无法提供 SSE：宁可直接拒绝，也不要让调用方收到一堆被缓冲
		// 到连接结束才出现的事件。
		WriteError(w, r, logger, Mapping{
			Status:  http.StatusInternalServerError,
			Code:    CodeInternal,
			Message: "当前连接不支持流式响应",
		})
		return
	}
	cursor, hasCursor, err := parseEventStreamCursor(r)
	if err != nil {
		WriteError(w, r, logger, Mapping{
			Status:  http.StatusBadRequest,
			Code:    CodeInvalidRequest,
			Message: err.Error(),
		})
		return
	}
	// 归属校验与起点校验都必须在写响应头之前完成。
	latest, err := source.Latest(r.Context())
	if err != nil {
		writeFailure(w, r, opts, err)
		return
	}
	switch {
	case !hasCursor:
		// 没有游标表示"只推送从现在开始写入的事件"：整份历史属于分页查询的职责，在这里
		// 重放一次只会让调用方拿到重复数据。
		cursor = latest
	case cursor > latest:
		// 超过最新事件标识的游标不可能来自真实事件：拒绝而不是静默等待，否则客户端的一个
		// 错误会表现成"连接正常但永远没有事件"。
		WriteError(w, r, logger, Mapping{
			Status:  http.StatusBadRequest,
			Code:    CodeInvalidRequest,
			Message: "事件游标超出当前最新的已持久化事件",
		})
		return
	}
	writeEventStreamHeaders(w.Header())
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	pumpEventStream(r.Context(), w, flusher, opts, routeID, source, cursor)
}

// parseEventStreamCursor 解析断线恢复游标。
//
// 优先级为 Last-Event-ID 请求头、last_event_id 查询参数：前者是浏览器自动重连使用的标准
// 位置，后者用于显式指定起点。两者都缺省时返回 hasCursor=false，由调用方按"从当前最新
// 事件开始"处理。
func parseEventStreamCursor(r *http.Request) (cursor int64, hasCursor bool, err error) {
	raw := strings.TrimSpace(r.Header.Get(lastEventIDHeader))
	if raw == "" {
		raw = strings.TrimSpace(r.URL.Query().Get(lastEventIDQuery))
	}
	if raw == "" {
		return 0, false, nil
	}
	parsed, parseErr := strconv.ParseInt(raw, 10, 64)
	if parseErr != nil || parsed < 0 {
		return 0, false, fmt.Errorf(
			"事件游标（%s 或 %s）必须是不小于 0 的整数",
			lastEventIDHeader,
			lastEventIDQuery,
		)
	}
	return parsed, true, nil
}

// writeEventStreamHeaders 写出 SSE 需要的响应头。
func writeEventStreamHeaders(header http.Header) {
	header.Set("Content-Type", "text/event-stream; charset=utf-8")
	// 事件流不能被任何中间层缓存或转换（压缩/transfer 重编码会破坏增量语义）。
	header.Set("Cache-Control", "no-cache, no-transform")
	header.Set("Connection", "keep-alive")
	// 反向代理（例如 nginx）默认会缓冲响应体，显式关闭以免事件被攒着不发。
	header.Set("X-Accel-Buffering", "no")
}

// pumpEventStream 按固定周期把游标之后的事件推送给调用方，直到底层连接或服务结束。
func pumpEventStream[T any](
	ctx context.Context,
	w io.Writer,
	flusher http.Flusher,
	opts Options,
	routeID string,
	source EventSource[T],
	cursor int64,
) {
	logger := opts.logger()
	logger.InfoContext(
		ctx,
		"事件流已建立",
		slog.String("route", routeID),
		slog.Int64("after_event_id", cursor),
	)
	poll := time.NewTicker(streamPollInterval)
	defer poll.Stop()
	heartbeat := time.NewTicker(streamHeartbeatInterval)
	defer heartbeat.Stop()

	// 连接建立后立即补发一次：历史查询与流建立之间的时间差已经被游标覆盖，这里只是不让
	// 这批事件等到第一个周期才出现。
	next, err := writePendingEvents(ctx, w, flusher, source, cursor)
	if err != nil {
		logStreamFailure(ctx, logger, routeID, cursor, err)
		return
	}
	cursor = next

	for {
		select {
		case <-ctx.Done():
			// 客户端断开或被取消：请求上下文已结束，日志仍然需要写出去。
			logStreamEnded(ctx, logger, routeID, "client_closed", cursor)
			return
		case <-opts.Shutdown:
			logStreamEnded(ctx, logger, routeID, "server_shutdown", cursor)
			return
		case <-heartbeat.C:
			if _, err := io.WriteString(w, streamHeartbeatFrame); err != nil {
				logStreamFailure(ctx, logger, routeID, cursor, err)
				return
			}
			flusher.Flush()
		case <-poll.C:
			next, err := writePendingEvents(ctx, w, flusher, source, cursor)
			if err != nil {
				logStreamFailure(ctx, logger, routeID, cursor, err)
				return
			}
			cursor = next
		}
	}
}

// writePendingEvents 连续读取并写出游标之后的全部事件，返回新的游标。
//
// 读取到空批即停止：积压会被连续取完，不必等下一个周期。游标只在整批全部写出成功后推进，
// 写失败时保留原游标并结束连接，避免把未送达的事件当成已送达。
func writePendingEvents[T any](
	ctx context.Context,
	w io.Writer,
	flusher http.Flusher,
	source EventSource[T],
	cursor int64,
) (int64, error) {
	for {
		if err := ctx.Err(); err != nil {
			return cursor, err
		}
		batch, err := source.After(ctx, cursor)
		if err != nil {
			return cursor, err
		}
		if len(batch.Events) == 0 {
			return cursor, nil
		}
		for _, event := range batch.Events {
			payload, err := json.Marshal(event.Payload)
			if err != nil {
				return cursor, fmt.Errorf("编码事件 %d 失败: %w", event.ID, err)
			}
			if err := writeEventFrame(w, event.ID, payload); err != nil {
				return cursor, err
			}
		}
		flusher.Flush()
		cursor = batch.Cursor
	}
}

// writeEventFrame 写出一条 SSE 消息帧。
//
// 帧里只有协议字段：id 是真实事件标识（浏览器重连时回传 Last-Event-ID），data 是经审查的
// 事件 JSON。刻意不使用 event: 字段——调用方按默认的 message 监听，因此不需要为推送额外
// 定义一套事件类型名。
func writeEventFrame(w io.Writer, eventID int64, payload []byte) error {
	if _, err := fmt.Fprintf(w, "id: %d\n", eventID); err != nil {
		return err
	}
	_, err := fmt.Fprintf(w, "data: %s\n\n", payload)
	return err
}

// logStreamEnded 记录事件流的正常结束。
func logStreamEnded(
	ctx context.Context,
	logger *slog.Logger,
	routeID string,
	reason string,
	cursor int64,
) {
	logger.InfoContext(
		context.WithoutCancel(ctx),
		"事件流结束",
		slog.String("route", routeID),
		slog.String("reason", reason),
		slog.Int64("cursor", cursor),
	)
}

// logStreamFailure 记录流开始之后的内部错误。
//
// 此时响应头已经写出，不能再写普通 JSON 响应：只记录诊断信息并结束连接，让客户端按 SSE
// 语义重连（重连会带上游标，未送达的事件仍然会被补发）。
func logStreamFailure(
	ctx context.Context,
	logger *slog.Logger,
	routeID string,
	cursor int64,
	err error,
) {
	if ctx.Err() != nil {
		// 连接已被调用方关闭：写失败是预期结果，不记为服务端内部错误。
		logStreamEnded(ctx, logger, routeID, "client_closed", cursor)
		return
	}
	logger.ErrorContext(
		context.WithoutCancel(ctx),
		"事件流因内部错误中断",
		slog.String("route", routeID),
		slog.String("error", err.Error()),
	)
}

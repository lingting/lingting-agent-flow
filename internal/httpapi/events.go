package httpapi

import (
	"time"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/domain"
)

// 历史查询相关的路径段。
const (
	// eventsSegment 是任务下事件时间线的路径段。
	eventsSegment = "events"
	// repairCyclesSegment 是步骤下修复周期历史的路径段。
	repairCyclesSegment = "repair-cycles"
)

// EventResponse 是一条事件的对外表示。
//
// `payload` 不出现在响应中：原始负载由各写入点自行拼装，历史数据里出现过内部
// 工作目录、容器标识与错误输出片段。对外只提供经审查的摘要文本；没有可公开
// 内容时 `summary` 缺省，由前端显示中性占位符。
type EventResponse struct {
	// ID 是数据库自增标识，在同一任务内单调递增，用于前端列表的稳定 key。
	ID         int64     `json:"id"`
	TaskID     string    `json:"task_id"`
	StepID     string    `json:"step_id,omitempty"`
	AttemptID  string    `json:"attempt_id,omitempty"`
	SessionID  string    `json:"session_id,omitempty"`
	EventType  string    `json:"event_type"`
	EventLabel string    `json:"event_label,omitempty"`
	TypeKnown  bool      `json:"type_known"`
	Summary    string    `json:"summary,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// EventTimelineResponse 是任务事件时间线的分页响应。
//
// 分页使用 `size` / `offset` 而不是页号：事件按时间顺序追加，位置语义比页号更
// 稳定，服务端也只需要一次偏移查询。`total` 始终是满足筛选条件的真实总数，
// 前端据此判断是否还有后续记录，不用当前页条数推算。
type EventTimelineResponse struct {
	TaskID  string          `json:"task_id"`
	Records []EventResponse `json:"records"`
	Total   int             `json:"total"`
	Size    int             `json:"size"`
	Offset  int             `json:"offset"`
	// LatestEventID 是本次读取时刻该任务最新的已持久化事件标识，没有事件时为 0。
	//
	// 它只在事件实时流上使用：调用方把它当作流的起点，就覆盖了"历史查询"与
	// "建立流连接"之间写入的事件，不必在两者之间留一个靠猜的等待窗口。
	LatestEventID int64 `json:"latest_event_id"`
}

// RepairCycleResponse 是一个修复周期的对外表示。
//
// `closed_at` 缺省表示"该周期还没有记录结束时间"，它不表示周期成功、失败或仍在
// 执行：结束时间只来自持久化记录，前端必须显示中性占位符。
type RepairCycleResponse struct {
	ID          string     `json:"id"`
	TaskID      string     `json:"task_id"`
	StepID      string     `json:"step_id"`
	Sequence    int        `json:"sequence"`
	MaxAttempts int        `json:"max_attempts"`
	OpenedBy    string     `json:"opened_by"`
	OpenedAt    time.Time  `json:"opened_at"`
	ClosedAt    *time.Time `json:"closed_at,omitempty"`
}

// RepairCycleHistoryResponse 是某步骤修复周期历史的响应。
//
// 始终返回全部已登记的周期（按序号升序），不分页：周期数量只由显式开启动作
// 产生，天然很小，分页只会让"到底开过几次"更难读。
type RepairCycleHistoryResponse struct {
	TaskID  string                `json:"task_id"`
	StepID  string                `json:"step_id"`
	Records []RepairCycleResponse `json:"records"`
	Total   int                   `json:"total"`
}

// eventResponse 把一条事件摘要转换为对外表示。
func eventResponse(summary app.EventSummary) EventResponse {
	event := summary.Event
	response := EventResponse{
		ID:         event.ID,
		TaskID:     event.TaskID.String(),
		EventType:  string(event.Type),
		EventLabel: summary.Label,
		TypeKnown:  summary.KnownType,
		Summary:    summary.Summary,
		CreatedAt:  event.CreatedAt,
	}
	if event.StepID != nil && !event.StepID.IsEmpty() {
		response.StepID = event.StepID.String()
	}
	if event.AttemptID != nil && !event.AttemptID.IsEmpty() {
		response.AttemptID = event.AttemptID.String()
	}
	if event.SessionID != nil && !event.SessionID.IsEmpty() {
		response.SessionID = event.SessionID.String()
	}
	return response
}

// repairCycleResponse 把一个修复周期转换为对外表示。
func repairCycleResponse(cycle domain.RepairCycle) RepairCycleResponse {
	return RepairCycleResponse{
		ID:          cycle.ID.String(),
		TaskID:      cycle.TaskID.String(),
		StepID:      cycle.StepID.String(),
		Sequence:    cycle.Sequence,
		MaxAttempts: cycle.MaxAttempts,
		OpenedBy:    cycle.OpenedBy,
		OpenedAt:    cycle.OpenedAt,
		ClosedAt:    cycle.ClosedAt,
	}
}

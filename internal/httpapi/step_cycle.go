package httpapi

import (
	"time"
)

// 执行周期路径段。
const (
	// openRepairCycleSegment 是"显式开启执行周期"动作的路径段。
	openRepairCycleSegment = "open-repair-cycle"
	// repairCycleEligibilitySegment 是"能否开启新的执行周期"只读查询的路径段。
	repairCycleEligibilitySegment = "repair-cycle-eligibility"
)

// OpenRepairCycleResponse 是一次执行周期开启的对外表示。
//
// 结构只描述周期登记与预算事实：`opened` 为 true 只说明新的预算作用域已登记，
// 不代表步骤已经执行、验证已经通过或任务已经完成。
type OpenRepairCycleResponse struct {
	TaskID string `json:"task_id"`
	StepID string `json:"step_id"`
	// CycleID 是新登记的执行周期标识，后续执行记录都归属于它。
	CycleID string `json:"cycle_id"`
	// CycleSequence 是该步骤内的周期序号。
	CycleSequence int `json:"cycle_sequence"`
	// MaxAttempts 是新周期生效的尝试次数上限（含首轮）。
	MaxAttempts int `json:"max_attempts"`
	// PreviousConsumed 是上一周期已消耗的尝试数。
	//
	// 它解释"为什么允许重置"：只有上一周期预算已用尽或策略不再允许修复时才允许
	// 开启新周期，调用方可以据此核验。
	PreviousConsumed int       `json:"previous_consumed"`
	OpenedAt         time.Time `json:"opened_at"`
}

// RepairCycleEligibilityResponse 是"能否开启新的执行周期"的只读结论。
//
// 字段分三组，互不替代：
//   - 归属与状态：`task_id` / `step_id` / `task_status` / `step_status`；
//   - 结论：`can_open_cycle` 只有在阻塞列表为空时为 true，`blocking` 是稳定类别，
//     `summary` 是面向用户的说明；
//   - 预算事实：`active_cycle` / `cycle_sequence` / `max_attempts` /
//     `consumed_attempts` / `remaining_attempts` / `attempts`，全部来自服务端依据
//     持久化记录计算的 `domain.DecideRepairBudget`，不是前端推断。
//
// `can_open_cycle` 为 true 只表示预算作用域可以登记：它不代表可以执行开发、
// 验证已经通过或任务即将完成。该结论只描述读取时刻的现场，写入口仍会重新校验。
type RepairCycleEligibilityResponse struct {
	TaskID     string `json:"task_id"`
	StepID     string `json:"step_id"`
	TaskStatus string `json:"task_status"`
	StepStatus string `json:"step_status"`
	// CanOpenCycle 表示当前读取到的服务端事实是否允许显式开启新的执行周期。
	CanOpenCycle bool `json:"can_open_cycle"`
	// Blocking 是稳定阻塞类别；允许时为空数组。
	Blocking []string `json:"blocking"`
	// Summary 是面向用户的准确说明。
	Summary string `json:"summary"`
	// ActiveCycle 表示是否存在活动执行周期。
	ActiveCycle bool `json:"active_cycle"`
	// CycleSequence 是判定所用周期的序号；没有任何周期登记时为 0。
	CycleSequence int `json:"cycle_sequence"`
	// MaxAttempts 是该周期生效的尝试次数上限（含首轮）。
	MaxAttempts int `json:"max_attempts"`
	// ConsumedAttempts 是该周期已消耗的尝试数（含首轮）。
	ConsumedAttempts int `json:"consumed_attempts"`
	// RemainingAttempts 是该周期剩余可用尝试数。
	RemainingAttempts int `json:"remaining_attempts"`
	// Attempts 是该步骤的历史尝试总数。
	Attempts int `json:"attempts"`
}

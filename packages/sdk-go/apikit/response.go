package apikit

import "net/http"

// Response 是类型化 Handler 的成功响应。
//
// 成功状态由返回类型决定，Handler 不自行选择状态码：200 / 201 / 202 / 204 与双状态都有
// 对应的标记类型。
type Response interface {
	// StatusCode 返回成功响应的 HTTP 状态码。
	StatusCode() int
	// Payload 返回响应体；无响应体时返回 nil。
	Payload() any
}

// Created 是 201 成功响应。
type Created[T any] struct {
	value T
}

// NewCreated 构造 201 响应。
func NewCreated[T any](value T) Created[T] {
	return Created[T]{value: value}
}

// StatusCode 返回 201。
func (r Created[T]) StatusCode() int {
	return http.StatusCreated
}

// Payload 返回响应体。
func (r Created[T]) Payload() any {
	return r.value
}

// Accepted 是 202 成功响应。
type Accepted[T any] struct {
	value T
}

// NewAccepted 构造 202 响应。
func NewAccepted[T any](value T) Accepted[T] {
	return Accepted[T]{value: value}
}

// StatusCode 返回 202。
func (r Accepted[T]) StatusCode() int {
	return http.StatusAccepted
}

// Payload 返回响应体。
func (r Accepted[T]) Payload() any {
	return r.value
}

// Status 是 200 或 202 的双状态成功响应。
//
// 只有"同一接口按真实状态给出 200 / 202"的接口使用它（例如环境构建状态）；其他接口用
// OK 表达 200，用 Created / Accepted 表达 201 / 202。
type Status[T any] struct {
	status int
	value  T
}

// OK 构造 200 响应。
func OK[T any](value T) Status[T] {
	return Status[T]{status: http.StatusOK, value: value}
}

// StatusOf 构造指定状态的双状态响应。
//
// 只接受 200 与 202：其他成功状态没有对应语义，使用它们属于生成期应当拒绝的错误。
func StatusOf[T any](status int, value T) Status[T] {
	return Status[T]{status: status, value: value}
}

// StatusCode 返回双状态响应中确定的状态码。
func (r Status[T]) StatusCode() int {
	if r.status == 0 {
		return http.StatusOK
	}
	return r.status
}

// Payload 返回响应体。
func (r Status[T]) Payload() any {
	return r.value
}

// NoContent 是 204 成功响应：只写状态码，不写响应体。
type NoContent struct{}

// StatusCode 返回 204。
func (NoContent) StatusCode() int {
	return http.StatusNoContent
}

// Payload 返回 nil。
func (NoContent) Payload() any {
	return nil
}

// EventStream 是 SSE 成功响应的类型契约：T 是单帧 data 的 JSON 载荷类型。
//
// 它**不实现** Response：类型化 SSE 适配层（Flusher、轮询、心跳、游标、关闭信号）属 p4，
// 在此之前生成器遇到 EventStream 返回值会显式失败，避免产出"看起来可用"却无法推送的路由。
type EventStream[T any] struct{}

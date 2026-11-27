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

// Success 是固定 200 的成功响应。
//
// 它与 Status 的区别是状态码集合固定：Status 表达"同一接口按真实状态给出 200 或 202"
// 的双状态语义，Success 只表达 200。IR 因此把两者记为不同的状态语义，SDK 不会把
// 固定 200 的接口误读成可能返回 202。
type Success[T any] struct {
	value T
}

// NewSuccess 构造 200 响应。
func NewSuccess[T any](value T) Success[T] {
	return Success[T]{value: value}
}

// StatusCode 返回 200。
func (r Success[T]) StatusCode() int {
	return http.StatusOK
}

// Payload 返回响应体。
func (r Success[T]) Payload() any {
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

// Probe 是按真实探测结论返回 200 或 503 的响应。
//
// 载荷在两种状态下完全相同：状态码只表达结论（200 通过、503 未通过），不使用错误载荷。
// 它与 Status 的区别是取值集合不同：Status 只表达 200 / 202，探针的 503 是"检查结果
// 不可用"，不是接口错误。
type Probe[T any] struct {
	status int
	value  T
}

// ProbeOK 构造 200 探针响应。
func ProbeOK[T any](value T) Probe[T] {
	return Probe[T]{status: http.StatusOK, value: value}
}

// ProbeUnavailable 构造 503 探针响应。
//
// 只有一个取值可构造，避免 Handler 自行决定状态码：探针结论只有"通过"与"未通过"。
func ProbeUnavailable[T any](value T) Probe[T] {
	return Probe[T]{status: http.StatusServiceUnavailable, value: value}
}

// StatusCode 返回探针结论对应的状态码。
func (r Probe[T]) StatusCode() int {
	if r.status == 0 {
		return http.StatusOK
	}
	return r.status
}

// Payload 返回响应体。
func (r Probe[T]) Payload() any {
	return r.value
}

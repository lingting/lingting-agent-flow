package apikit

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
)

// 错误代码：面向调用方的稳定标识。
//
// 取值与既有 HTTP 契约完全一致，前端按 code 区分错误类别；新增取值只能追加，不得
// 改变已发布取值的语义。
const (
	// CodeNotFound 表示请求的接口或资源不存在。
	CodeNotFound = "not_found"
	// CodeMethodNotAllowed 表示路径存在但不支持该 HTTP 方法。
	CodeMethodNotAllowed = "method_not_allowed"
	// CodeInternal 表示服务内部错误。
	CodeInternal = "internal_error"
	// CodeInvalidRequest 表示请求体或查询参数不合法。
	CodeInvalidRequest = "invalid_request"
	// CodeConflict 表示资源当前状态不允许该操作。
	CodeConflict = "state_conflict"
	// CodePreconditionFailed 表示执行所需的前置条件尚未满足。
	CodePreconditionFailed = "precondition_failed"
	// CodeExecutionFailed 表示执行已经发生但未成功。
	CodeExecutionFailed = "execution_failed"
	// CodeExecutionNotPersisted 表示执行已结束但最终状态未能完整写入。
	CodeExecutionNotPersisted = "execution_not_persisted"
	// CodeEnvironmentUnavailable 表示环境管理或后台构建能力不可用。
	CodeEnvironmentUnavailable = "environment_management_unavailable"
	// CodeEnvironmentBuildInProgress 表示该环境已有构建在进行中。
	CodeEnvironmentBuildInProgress = "environment_build_in_progress"
	// CodeEnvironmentBuildFailed 表示构建已经执行且确定失败。
	CodeEnvironmentBuildFailed = "environment_build_failed"
	// CodeEnvironmentBuildUncertain 表示构建被中断，结果无法确认。
	CodeEnvironmentBuildUncertain = "environment_build_uncertain"
	// CodeEnvironmentInitFailed 表示环境工作空间的远程初始化失败。
	CodeEnvironmentInitFailed = "environment_init_failed"
)

// internalErrorMessage 是内部错误对外统一使用的说明。
//
// 底层细节只写日志：调用方拿到的是稳定文案，不是存储或进程内部信息。
const internalErrorMessage = "服务内部错误"

// ErrorBody 是统一错误描述，形状与既有 HTTP 契约一致。
type ErrorBody struct {
	// Code 是稳定的机器可读错误代码。
	Code string `json:"code"`
	// Message 是面向用户的中文说明。
	Message string `json:"message"`
	// RequestID 是本次请求的标识，缺省时不输出。
	RequestID string `json:"request_id,omitempty"`
}

// ErrorResponse 是统一错误响应结构。
//
// OperationResult 只由类型化错误载荷携带：失败语义不变，error.code 仍是权威的失败
// 类别；载荷缺席时响应形状与不带载荷的版本完全一致。
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
	// OperationResult 是可选的结构化执行事实。
	OperationResult any `json:"operation_result,omitempty"`
}

// Mapping 是一次错误映射结果。
type Mapping struct {
	// Status 是写出的 HTTP 状态码。
	Status int
	// Code 是错误响应中的稳定错误代码。
	Code string
	// Message 是面向用户的错误说明。
	Message string
	// Payload 是可选的结构化执行事实，写出为 operation_result；为空表示不带该字段。
	Payload any
}

// Rule 是错误映射表的一条声明，按 errors.Is 或 errors.As 分类。
//
// 同一条规则只用其中一种匹配方式：Err 非空时按 errors.Is 比较，否则按 Type 做
// errors.As 类型匹配。两者都为空属于无效规则，永远不会命中。
type Rule struct {
	// Err 是被分类的哨兵错误，按 errors.Is 比较。
	Err error
	// Type 是按 errors.As 比较的错误类型，填写该类型的零值（例如 app.SomeError{}）。
	//
	// 它用于"同一类失败共享一个错误码，但底层原因各不相同"的场景：哨兵无法表达
	// 这种分类，类型可以。
	Type any
	// Status 是命中后的 HTTP 状态码。
	Status int
	// Code 是命中后的错误代码。
	Code string
}

// matches 判断规则是否命中给定错误。
func (r Rule) matches(err error) bool {
	switch {
	case r.Err != nil:
		return errors.Is(err, r.Err)
	case r.Type != nil:
		target, ok := errorAsTarget(r.Type)
		if !ok {
			return false
		}
		return errors.As(err, target)
	default:
		return false
	}
}

// errorAsTarget 为类型规则构造 errors.As 的接收目标。
//
// errors.As 要求 target 指向的类型实现 error（或指向接口）。规则里声明的零值可能有两种
// 形态，二者都要能命中：
//
//   - 值类型零值（例如 app.EnvironmentInitError{}，其 Error / Unwrap 定义在指针上）：
//     必须传 **T，因为 *T 实现 error、T 不实现；
//   - 指针零值（例如 &app.SomeError{}）：声明本身就是 *T，此时传 **T 才与声明同型。
//
// 因此统一按 reflect.New(reflect.PtrTo(声明类型)) 构造 **T。每次调用新建目标，多个请求
// 之间不共享可变状态。
func errorAsTarget(declared any) (any, bool) {
	declaredType := reflect.TypeOf(declared)
	if declaredType == nil {
		return nil, false
	}
	target := reflect.New(reflect.PtrTo(declaredType))
	if !assignableToError(target) {
		return nil, false
	}
	return target.Interface(), true
}

// assignableToError 判断 errors.As 是否接受该目标。
//
// 它复刻 errors.As 的校验条件：目标必须是非 nil 指针，且其指向的类型实现 error 或是接口。
func assignableToError(target reflect.Value) bool {
	if target.Kind() != reflect.Pointer || target.IsNil() {
		return false
	}
	pointee := target.Type().Elem()
	return pointee.Kind() == reflect.Interface || pointee.Implements(errorInterfaceType)
}

// errorInterfaceType 是内置 error 接口的反射类型。
var errorInterfaceType = reflect.TypeOf((*error)(nil)).Elem()

// ErrorTable 是按声明顺序匹配的错误映射表。
//
// 匹配依据是错误类别，不解析错误文本：同一底层错误在不同接口映射不一致时，由表内的
// 规则顺序显式表达，不在 Handler 内自行选择状态码。包级不保存任何表实例，表只由装配
// 方通过 Options.Errors 传入。
type ErrorTable struct {
	// rules 是声明顺序，即匹配顺序。
	rules []Rule
}

// NewErrorTable 构造错误映射表。
//
// 规则顺序即匹配顺序：更具体的哨兵必须排在更宽泛的包装哨兵之前。
func NewErrorTable(rules []Rule) *ErrorTable {
	return &ErrorTable{rules: rules}
}

// Map 返回错误对应的映射结果。
//
// 协议层可判定的失败优先识别：请求解析错误（RequestError）为 400 invalid_request，
// 执行结论错误（OutcomeError）为 500 + 该错误自带的执行结论代码。命中规则时状态码、
// 错误码取自规则，文案取错误自身的文本；未命中任何规则时按内部错误处理：500 +
// internal_error，文案固定隐藏，也不附加结构化载荷（未知异常下无法确认载荷可信）。
func (t *ErrorTable) Map(err error) Mapping {
	var invalid *RequestError
	if errors.As(err, &invalid) {
		return Mapping{
			Status:  http.StatusBadRequest,
			Code:    CodeInvalidRequest,
			Message: invalid.message,
		}
	}
	var outcome *OutcomeError
	if errors.As(err, &outcome) {
		return Mapping{
			Status:  http.StatusInternalServerError,
			Code:    string(outcome.code),
			Message: outcome.message,
			Payload: emptyAsNil(outcome.payload),
		}
	}
	if t != nil {
		for _, rule := range t.rules {
			if !rule.matches(err) {
				continue
			}
			return Mapping{
				Status:  rule.Status,
				Code:    rule.Code,
				Message: strings.TrimSpace(err.Error()),
				Payload: payloadOf(err),
			}
		}
	}
	return Mapping{
		Status:  http.StatusInternalServerError,
		Code:    CodeInternal,
		Message: internalErrorMessage,
	}
}

// Failure 是携带结构化执行事实的错误。
//
// 它只承载载荷，不改变错误类别：适配层仍按错误本身映射状态码与错误码，载荷只决定
// 响应里是否出现 operation_result。
type Failure struct {
	// err 是原始错误，参与映射与日志。
	err error
	// payload 是结构化执行事实。
	payload any
}

// Fail 把执行事实附加到错误上，由适配层写出为 operation_result。
//
// err 为空时返回 nil：没有失败就不要构造失败响应。payload 为 nil（含类型化零点）时
// 等同于未附加载荷。
func Fail(err error, payload any) error {
	if err == nil {
		return nil
	}
	return &Failure{err: err, payload: payload}
}

// Error 返回原始错误的说明。
func (f *Failure) Error() string {
	if f == nil || f.err == nil {
		return ""
	}
	return f.err.Error()
}

// Unwrap 暴露原始错误，保留其类别供映射与 errors.Is / errors.As 继续判断。
func (f *Failure) Unwrap() error {
	if f == nil {
		return nil
	}
	return f.err
}

// payloadOf 返回错误携带的结构化执行事实，未携带时返回 nil。
func payloadOf(err error) any {
	var failure *Failure
	if !errors.As(err, &failure) {
		return nil
	}
	return emptyAsNil(failure.payload)
}

// emptyAsNil 把 nil 与类型化零点统一折叠为 nil。
//
// 接口里保存的类型化 nil 指针不是 nil，直接写进响应会输出 `null`；载荷不存在时应当
// 整字段缺席。
func emptyAsNil(value any) any {
	if value == nil {
		return nil
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Interface, reflect.Chan, reflect.Func:
		if reflected.IsNil() {
			return nil
		}
	}
	return value
}

// RequestError 是请求解析失败产生的错误。
//
// 它只表达 400 invalid_request：请求体或查询参数不合法由适配层判定，Handler 不重复
// 判断协议层细节。
type RequestError struct {
	message string
}

// Error 返回面向用户的说明。
func (e *RequestError) Error() string {
	return e.message
}

// invalidRequest 构造请求解析失败错误。
func invalidRequest(format string, args ...any) error {
	return &RequestError{message: fmt.Sprintf(format, args...)}
}

// ConclusionCode 是「执行已经发生、但结论不是成功」的受限错误代码集合。
//
// 它把这类结论收敛成封闭取值：新增结论只能在这里追加常量，Handler 不能自选任意
// 错误代码。取值本身就是面向调用方的稳定错误代码。
type ConclusionCode string

// 结论代码取值。
const (
	// ConclusionExecutionFailed 表示执行已经发生但没有成功。
	ConclusionExecutionFailed ConclusionCode = CodeExecutionFailed
	// ConclusionExecutionNotPersisted 表示执行已结束但最终状态没有可靠写入。
	ConclusionExecutionNotPersisted ConclusionCode = CodeExecutionNotPersisted
	// ConclusionEnvironmentBuildFailed 表示环境构建已经执行且确定失败。
	ConclusionEnvironmentBuildFailed ConclusionCode = CodeEnvironmentBuildFailed
	// ConclusionEnvironmentBuildUncertain 表示环境构建被中断，结果无法确认。
	ConclusionEnvironmentBuildUncertain ConclusionCode = CodeEnvironmentBuildUncertain
)

// OutcomeError 是"执行已经发生，但结论不是成功"的受限失败。
//
// 它与 RequestError 同属协议层可判定的失败：状态码固定 500，错误码只能取自
// ConclusionCode 的声明集合。Handler 用它表达"服务没有返回错误，但真实执行结论不是
// 成功"，不需要、也不允许自行选择任意状态码与错误码。
type OutcomeError struct {
	// code 是错误代码，取值只来自 ConclusionCode 的声明集合。
	code ConclusionCode
	// message 是面向用户的说明，原样写出。
	message string
	// payload 是可选的结构化执行事实，写出为 operation_result。
	payload any
}

// Error 返回面向用户的说明。
func (e *OutcomeError) Error() string {
	return e.message
}

// Failed 构造「执行已发生但没有成功」的失败。
//
// payload 通常会带本次执行的真实结论，调用方据此判断现场；payload 为 nil 时响应
// 形状与不带载荷的版本一致。
func Failed(message string, payload any) error {
	return &OutcomeError{code: ConclusionExecutionFailed, message: message, payload: payload}
}

// NotPersisted 构造「执行已结束但最终状态没有可靠写入」的失败。
func NotPersisted(message string, payload any) error {
	return &OutcomeError{code: ConclusionExecutionNotPersisted, message: message, payload: payload}
}

// Concluded 构造「执行已经发生、结论是 code」的失败。
//
// code 只能取自 ConclusionCode 的声明集合：状态固定 500，Handler 不能借它自选任意
// 状态码。它覆盖 Failed / NotPersisted 之外的真实结论（例如环境构建失败与结果不确定）。
func Concluded(code ConclusionCode, message string, payload any) error {
	return &OutcomeError{code: code, message: message, payload: payload}
}

// InvalidRequest 构造「请求本身不合法」的失败。
//
// 它固定映射为 400 invalid_request，供需要在校验阶段自行判定取值的 Handler 使用：
// 这类校验（例如路径段取值）不属于解析层能力，但状态码与错误码同样不允许 Handler 自选。
func InvalidRequest(message string) error {
	return &RequestError{message: message}
}

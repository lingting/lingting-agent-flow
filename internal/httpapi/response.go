// Package httpapi 实现 AgentFlow 的本地 HTTP API。
//
// 本包只做协议转换：请求解析、JSON 编码与状态码映射；业务规则位于 app 与各领域包。
// 所有 API 路径统一挂在 /api/v1 前缀下，前端使用同源相对路径访问。
package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// 错误代码：面向调用方的稳定标识，取值定义在 packages/sdk-go/apikit。
//
// 旧路由表与类型化路由共用同一份取值：前端按 code 区分错误类别，展示文案由 message
// 提供，两套路由不得各自维护一套字符串。
const (
	CodeNotFound                   = apikit.CodeNotFound
	CodeMethodNotAllowed           = apikit.CodeMethodNotAllowed
	CodeInternal                   = apikit.CodeInternal
	CodeInvalidRequest             = apikit.CodeInvalidRequest
	CodeConflict                   = apikit.CodeConflict
	CodePreconditionFailed         = apikit.CodePreconditionFailed
	CodeExecutionFailed            = apikit.CodeExecutionFailed
	CodeExecutionNotPersisted      = apikit.CodeExecutionNotPersisted
	CodeEnvironmentUnavailable     = apikit.CodeEnvironmentUnavailable
	CodeEnvironmentBuildInProgress = apikit.CodeEnvironmentBuildInProgress
	CodeEnvironmentBuildFailed     = apikit.CodeEnvironmentBuildFailed
	CodeEnvironmentBuildUncertain  = apikit.CodeEnvironmentBuildUncertain
	CodeEnvironmentInitFailed      = apikit.CodeEnvironmentInitFailed
)

// ErrorBody 是统一的错误描述。
type ErrorBody struct {
	// Code 是稳定的机器可读错误代码。
	Code string `json:"code"`
	// Message 是面向用户的中文说明，不包含内部实现细节与敏感数据。
	Message string `json:"message"`
	// RequestID 是本次请求的标识，便于与日志对应，缺省时不输出。
	RequestID string `json:"request_id,omitempty"`
}

// ErrorResponse 是统一的错误响应结构，前端只需解析这一个形状。
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
	// OperationResult 是可选的结构化执行事实，只在服务端确实产生了可以安全输出的执行
	// 结果时出现，缺省时不输出该字段，响应形状与旧版本完全一致。
	//
	// 它的存在不改变错误语义：带该字段的响应仍然是失败响应，`error.code` 依旧是权威的
	// 失败类别，`operation_result.verified` 为 true 也不代表本次 HTTP 请求成功。
	OperationResult *ExecuteAndValidateStepResponse `json:"operation_result,omitempty"`
}

// errorResponse 构造错误响应。
func errorResponse(code, message, requestID string) ErrorResponse {
	return ErrorResponse{Error: ErrorBody{Code: code, Message: message, RequestID: requestID}}
}

// writeErrorWithOperationResult 写出可选携带结构化执行事实的统一错误响应。
//
// operationResult 为 nil 时与 writeError 完全等价：没有产生可靠执行结果的失败路径保持
// 原有响应形状。
func writeErrorWithOperationResult(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	status int,
	code string,
	message string,
	operationResult *ExecuteAndValidateStepResponse,
) {
	payload := errorResponse(code, message, requestIDFrom(r.Context()))
	payload.OperationResult = operationResult
	writeJSON(w, r, logger, status, payload)
}

// writeJSON 以 JSON 写出响应。
//
// 实现只有一份（packages/sdk-go/apikit）：旧路由表与类型化路由写出的响应头、状态码与
// 编码失败处理完全一致。
func writeJSON(w http.ResponseWriter, r *http.Request, logger *slog.Logger, status int, payload any) {
	apikit.WriteJSON(w, r, logger, status, payload)
}

// writeError 写出统一错误响应。
func writeError(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	status int,
	code string,
	message string,
) {
	apikit.WriteError(w, r, logger, apikit.Mapping{Status: status, Code: code, Message: message})
}

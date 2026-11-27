package apikit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
)

// RequestIDHeader 是请求标识的响应头名称。
const RequestIDHeader = "X-Request-Id"

// requestIDKey 是请求标识在 context 中的键。
type requestIDKey struct{}

// WithRequestID 为每个请求生成标识并写入响应头与 context。
//
// 请求标识只用于把响应与日志关联，不参与业务判断，也不接受外部传入值；因此全仓库只有
// 这一份实现（类型化路由与旧路由表共用）。
func WithRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := newRequestID()
		w.Header().Set(RequestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
	})
}

// RequestIDFrom 返回当前请求的标识，缺失时返回空字符串。
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// newRequestID 生成 16 字节随机标识的十六进制形式。
//
// 随机源失败时返回空字符串：请求标识不是业务必需信息，不能因此让请求失败。
func newRequestID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return ""
	}
	return hex.EncodeToString(buf[:])
}

// WriteJSON 以 JSON 写出响应。
//
// 编码失败时只记录日志，不再改动已写出的状态码；payload 为 nil 时只写状态码。
func WriteJSON(w http.ResponseWriter, r *http.Request, logger *slog.Logger, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(payload); err != nil && logger != nil {
		logger.WarnContext(r.Context(), "写出 JSON 响应失败", slog.String("error", err.Error()))
	}
}

// WriteError 写出统一错误响应，并注入当前请求标识与可选的结构化执行事实。
func WriteError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, mapping Mapping) {
	WriteJSON(w, r, logger, mapping.Status, ErrorResponse{
		Error: ErrorBody{
			Code:      mapping.Code,
			Message:   mapping.Message,
			RequestID: RequestIDFrom(r.Context()),
		},
		OperationResult: emptyAsNil(mapping.Payload),
	})
}

// WriteAPINotFound 写出统一格式的 404。
//
// 未注册的 /api、/api/ 与其余 API 路径都走这一处：未知接口只得到 JSON 错误，不会落到
// 前端的 SPA 回退上。
func WriteAPINotFound(w http.ResponseWriter, r *http.Request, logger *slog.Logger) {
	WriteError(w, r, logger, Mapping{
		Status:  http.StatusNotFound,
		Code:    CodeNotFound,
		Message: "接口不存在: " + r.URL.Path,
	})
}

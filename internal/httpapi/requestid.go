package httpapi

import (
	"context"
	"net/http"

	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// withRequestID 为每个请求生成标识，并回写到响应头。
//
// 实现只有一份（packages/sdk-go/apikit）：旧路由表与类型化路由共用同一套请求标识，
// 错误响应里的 request_id 与响应头始终指向同一个值。
func withRequestID(next http.Handler) http.Handler {
	return apikit.WithRequestID(next)
}

// requestIDFrom 返回当前请求的标识，缺失时返回空字符串。
func requestIDFrom(ctx context.Context) string {
	return apikit.RequestIDFrom(ctx)
}

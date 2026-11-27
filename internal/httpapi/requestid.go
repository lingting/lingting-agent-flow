package httpapi

import (
	"net/http"

	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// withRequestID 为每个请求生成标识，并回写到响应头。
//
// 实现只有一份（packages/sdk-go/apikit）：错误响应里的 request_id 与响应头始终指向
// 同一个值。
func withRequestID(next http.Handler) http.Handler {
	return apikit.WithRequestID(next)
}

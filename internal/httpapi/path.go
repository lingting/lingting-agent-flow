package httpapi

import (
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// APIRoot 是全部后端接口的保留路径前缀。
//
// 该路径空间专用于 API：未注册的路径返回统一 JSON 错误，永远不会回退到前端页面。
const APIRoot = "/api"

// APIPrefix 是当前接口版本的前缀，具体接口都注册在它下面。
const APIPrefix = APIRoot + "/v1"

// IsAPIPath 判断请求路径是否属于 API 保留路径空间。
//
// 判定实现在 packages/sdk-go/apikit：与路由运行时共用同一处，避免对 "/apiary"、
// "apix" 这类路径得出与注册不一致的结论。
func IsAPIPath(path string) bool {
	return apikit.IsAPIPath(path)
}

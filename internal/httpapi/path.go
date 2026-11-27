package httpapi

import (
	"net/http"
	"strings"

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
// 判定实现在 packages/sdk-go/apikit：与类型化路由运行时共用同一处，避免两套路由对
// "/apiary"、"apix" 这类路径得出不同结论。
func IsAPIPath(path string) bool {
	return apikit.IsAPIPath(path)
}

// pathID 返回路径参数去掉首尾空白后的取值。
//
// 组合路由后，路径参数由 ServeMux 解码并交给 Request.PathValue；两侧空白不参与标识
// 与业务取值，与集中路由之前的段解析保持一致。
func pathID(r *http.Request, name string) string {
	return strings.TrimSpace(r.PathValue(name))
}

// validPathID 判断路径参数能否作为单个资源标识使用。
//
// 空白标识与含路径分隔符的取值一律无效：ServeMux 会对路径段做百分号解码，编码的
// %2F 会解码成 /，这类取值不能被当作一个标识交给业务服务，必须按接口不存在处理。
func validPathID(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	return trimmed != "" && !strings.Contains(trimmed, "/")
}

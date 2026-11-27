package apikit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// API 路径空间的公共常量。
const (
	// APIRoot 是全部后端接口的保留路径前缀。
	//
	// 该路径空间专用于 API：未注册的路径返回统一 JSON 错误，永远不会回退到前端页面。
	APIRoot = "/api"
	// APIVersionPrefix 是当前接口版本的前缀，具体接口都注册在它下面。
	APIVersionPrefix = APIRoot + "/v1"
)

// IsAPIPath 判断请求路径是否属于 API 保留路径空间。
//
// 判定按路径段边界进行：/api、/api/、/api/v1/health 属于 API，而 /apiary、/apix 不属于。
// 因此不能用简单的字符串前缀判断，否则会把普通页面路径误判为接口。
func IsAPIPath(path string) bool {
	return path == APIRoot || strings.HasPrefix(path, APIRoot+"/")
}

// Availability 描述一条路由的依赖可用性。
//
// 不可用时无论请求方法是什么都先返回 503，且文案由接口自己给出（不同接口的缺失依赖
// 说明不同）；错误码默认为 internal_error，接口可以声明专用取值。
type Availability struct {
	// Available 为 true 表示依赖齐备，可以进入后续检查。
	Available bool
	// Message 是依赖缺失时返回给调用方的说明。
	Message string
	// Code 是依赖缺失时使用的错误代码，为空表示 internal_error。
	//
	// 只有接口在依赖缺失时对外声明了专用错误码（例如环境管理能力不可用）才需要填写：
	// 错误码仍由运行时统一写出，Handler 不能自行选择状态码。
	Code string
}

// Available 返回依赖齐备的可用性。
func Available() Availability {
	return Availability{Available: true}
}

// Unavailable 返回依赖缺失的可用性。
func Unavailable(message string) Availability {
	return Availability{Message: message}
}

// UnavailableWithCode 返回带专用错误码的依赖缺失可用性。
//
// code 为空时等价于 Unavailable：缺失依赖仍按 internal_error 报告。
func UnavailableWithCode(code string, message string) Availability {
	return Availability{Message: message, Code: code}
}

// Input 是通过前置检查的请求输入。
//
// 生成代码只通过它构造标记类型参数；它不暴露 http.ResponseWriter，也不让 Handler 绕开
// 标记类型自行解析 HTTP 输入。
type Input struct {
	request *http.Request
	path    map[string]string
}

// Context 返回请求上下文。
func (in *Input) Context() context.Context {
	return in.request.Context()
}

// PathValue 返回已校验并去掉首尾空白的路径参数。
func (in *Input) PathValue(name string) string {
	return in.path[name]
}

// QueryValues 返回查询参数。
func (in *Input) QueryValues() url.Values {
	return in.request.URL.Query()
}

// HeaderValues 返回请求头。
func (in *Input) HeaderValues() http.Header {
	return in.request.Header
}

// Body 返回请求体读取器，读取次数由 Handler 侧的解析函数决定。
func (in *Input) Body() io.Reader {
	return in.request.Body
}

// Handler 是生成代码提供的逐接口调用闭包。
type Handler func(ctx context.Context, in *Input) (Response, error)

// RouteSpec 是一条已生成路由的注册信息。
type RouteSpec struct {
	// Method 是 HTTP 方法（大写）。
	Method string
	// Path 是完整路径模式，形如 /api/v1/roles/{roleID}。
	Path string
	// PathParams 是路径占位符名称，顺序与 Handler 签名中的 Path 参数一致。
	PathParams []string
	// Streaming 表示该路由的响应是流式（SSE）。
	//
	// 流式路由的 405 与 Allow 规则与非流式不同：事件流没有可以结束的响应体，HEAD 不能被
	// 当作"GET 去掉响应体"执行，因此 Allow 不追加 HEAD，非 GET 方法一律 405。
	Streaming bool
	// Availability 是该路由的依赖可用性。
	Availability Availability
	// Handler 是调用类型化 Handler 并构造成功响应的闭包。
	Handler Handler
}

// ID 返回路由的稳定标识：Method + 空格 + Path 模板。
//
// 它只用于日志与诊断：流式响应的推送循环与业务无关，日志里不放任务标识一类的业务字段。
func (s RouteSpec) ID() string {
	return s.Method + " " + s.Path
}

// methodOrder 是方法在 Allow 头与 405 文案中的固定顺序。
//
// 顺序与既有接口契约逐一核对过（GET、POST、PATCH、PUT、DELETE），HEAD 不单独注册，
// 由 GET 派生后紧跟 GET 出现。
var methodOrder = []string{
	http.MethodGet,
	http.MethodPost,
	http.MethodPatch,
	http.MethodPut,
	http.MethodDelete,
}

// Register 把生成的路由注册到 mux。
//
// 按路径分组注册：每个方法一个方法模式处理器，另加一个不限方法的兜底处理器给出统一
// JSON 405。标准库自带的 405 是纯文本，与统一错误协议不兼容，因此必须由这里接管。
func Register(mux *http.ServeMux, routes []RouteSpec, opts Options) {
	for _, group := range groupRoutes(routes) {
		registerGroup(mux, group, opts)
	}
}

// routeGroup 是同一路径下全部方法的注册信息。
type routeGroup struct {
	path         string
	pathParams   []string
	availability Availability
	// streaming 表示该路径的方法处理器返回流式响应。
	//
	// 同组必须一致：同一路径既有流式又有非流式方法时，Allow 与 405 规则无法统一表达。
	streaming bool
	entries   []RouteSpec
}

// groupRoutes 按路径分组并校验同组信息一致。
//
// 同组不一致（路径参数或可用性不同）属于生成器应当拒绝的定义错误，这里直接 panic：
// 注册阶段的定义错误不能被静默吞掉，也不能退化成某个方法上的错误响应。
func groupRoutes(routes []RouteSpec) []routeGroup {
	index := make(map[string]int, len(routes))
	groups := make([]routeGroup, 0, len(routes))
	for _, route := range routes {
		position, ok := index[route.Path]
		if !ok {
			index[route.Path] = len(groups)
			groups = append(groups, routeGroup{
				path:         route.Path,
				pathParams:   route.PathParams,
				availability: route.Availability,
				streaming:    route.Streaming,
				entries:      []RouteSpec{route},
			})
			continue
		}
		group := &groups[position]
		if !sameStrings(group.pathParams, route.PathParams) {
			panic(fmt.Sprintf("路由 %s 的路径参数声明不一致", route.Path))
		}
		if group.streaming != route.Streaming {
			panic(fmt.Sprintf("路由 %s 的流式响应声明不一致", route.Path))
		}
		if group.availability != route.Availability {
			panic(fmt.Sprintf("路由 %s 的依赖可用性声明不一致", route.Path))
		}
		group.entries = append(group.entries, route)
	}
	sort.Slice(groups, func(left, right int) bool {
		return groups[left].path < groups[right].path
	})
	for _, group := range groups {
		sort.Slice(group.entries, func(left, right int) bool {
			return methodRank(group.entries[left].Method) < methodRank(group.entries[right].Method)
		})
	}
	return groups
}

// sameStrings 判断两个字符串切片是否完全相同。
func sameStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

// methodRank 返回方法在固定顺序中的位置，未知方法排在最后。
func methodRank(method string) int {
	for index, known := range methodOrder {
		if method == known {
			return index
		}
	}
	return len(methodOrder)
}

// registerGroup 注册一组路由的方法处理器与 405 兜底处理器。
func registerGroup(mux *http.ServeMux, group routeGroup, opts Options) {
	logger := opts.logger()
	allow := allowHeader(group)
	message := methodNotAllowedMessage(group)
	for _, entry := range group.entries {
		route := entry
		mux.HandleFunc(route.Method+" "+group.path, func(w http.ResponseWriter, r *http.Request) {
			input, ok := precheck(w, r, group, logger)
			if !ok {
				return
			}
			// 方法判定排在依赖可用性与路径解析之后（D6）。标准库的 GET 模式同时匹配 HEAD，
			// 而流式响应没有可以结束的响应体：HEAD 不能被当作"GET 去掉响应体"执行，直接拒绝。
			if route.Streaming && r.Method != route.Method {
				writeMethodNotAllowed(w, r, logger, allow, message)
				return
			}
			serveRoute(w, r, group, route, input, opts)
		})
	}
	// 兜底处理器同样先跑前置检查：依赖缺失与路径取值非法在方法判定之前生效。
	mux.HandleFunc(group.path, func(w http.ResponseWriter, r *http.Request) {
		if _, ok := precheck(w, r, group, logger); !ok {
			return
		}
		writeMethodNotAllowed(w, r, logger, allow, message)
	})
}

// writeMethodNotAllowed 写出统一的 405 响应。
func writeMethodNotAllowed(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	allow string,
	message string,
) {
	w.Header().Set("Allow", allow)
	WriteError(w, r, logger, Mapping{
		Status:  http.StatusMethodNotAllowed,
		Code:    CodeMethodNotAllowed,
		Message: message,
	})
}

// precheck 执行依赖可用性与路径参数校验。
//
// 顺序由 D6 固定：依赖可用性 → 路径解析 → 段值校验（后续批次接入）→ 方法判定。
func precheck(
	w http.ResponseWriter,
	r *http.Request,
	group routeGroup,
	logger *slog.Logger,
) (*Input, bool) {
	if !group.availability.Available {
		code := group.availability.Code
		if code == "" {
			code = CodeInternal
		}
		WriteError(w, r, logger, Mapping{
			Status:  http.StatusServiceUnavailable,
			Code:    code,
			Message: group.availability.Message,
		})
		return nil, false
	}
	values := make(map[string]string, len(group.pathParams))
	for _, name := range group.pathParams {
		// 路径取值先去掉首尾空白；空白或解码后含 / 的取值不能作为标识交给业务层，
		// 一律按接口不存在处理。
		raw := strings.TrimSpace(r.PathValue(name))
		if raw == "" || strings.Contains(raw, "/") {
			WriteAPINotFound(w, r, logger)
			return nil, false
		}
		values[name] = raw
	}
	// 段值校验（环境类型 / 名称 / 版本号 → 400）留在 Handler：它属于接口语义，由
	// apikit.InvalidRequest 给出固定 400 + invalid_request，适配层只判定"能否作为标识"。
	return &Input{request: r, path: values}, true
}

// serveRoute 执行一条已注册路由。
//
// 前置检查（依赖可用性 → 路径解析 → 方法判定）由 registerGroup 在调用之前完成：方法处理器
// 与 405 兜底处理器共用同一段顺序，输入在这里已经是校验过的结果。
func serveRoute(
	w http.ResponseWriter,
	r *http.Request,
	group routeGroup,
	route RouteSpec,
	input *Input,
	opts Options,
) {
	response, err := route.Handler(r.Context(), input)
	if err != nil {
		writeFailure(w, r, opts, err)
		return
	}
	if response == nil {
		writeFailure(w, r, opts, fmt.Errorf("路由 %s %s 没有返回响应", route.Method, group.path))
		return
	}
	// 流式响应自带状态码与响应头，并且不会一次性结束：连接交给适配层继续推送。
	if stream, ok := response.(streamResponse); ok {
		stream.pushStream(w, r, opts, route.ID())
		return
	}
	status := response.StatusCode()
	if status == http.StatusNoContent {
		w.WriteHeader(status)
		return
	}
	WriteJSON(w, r, opts.logger(), status, response.Payload())
}

// writeFailure 把 Handler 错误映射为统一错误响应。
//
// 映射、内部错误隐藏与载荷写出都在这一处完成：内部错误只记一次日志，底层不再重复
// 打印；Handler 用 apikit.Fail 附加的执行事实随响应写成 operation_result，Handler
// 自己不写响应。执行结论错误（OutcomeError）不是内部异常，不记日志：它是被如实报告
// 的业务结论，与旧实现的日志行为一致。
func writeFailure(w http.ResponseWriter, r *http.Request, opts Options, err error) {
	logger := opts.logger()
	mapping := opts.Errors.Map(err)
	var outcome *OutcomeError
	if mapping.Status >= http.StatusInternalServerError && !errors.As(err, &outcome) {
		logger.ErrorContext(r.Context(), "接口处理失败", slog.String("error", err.Error()))
	}
	WriteError(w, r, logger, mapping)
}

// allowHeader 返回 405 响应的 Allow 头取值。
// 取值与该路径已注册的方法集合一致：存在 GET 时追加 HEAD（标准库的 GET 模式同时匹配
// HEAD，因此不单独注册 HEAD）。流式路径例外：事件流没有可以结束的响应体，HEAD 不会被
// 当作"GET 去掉响应体"执行，因此 Allow 只列出真实注册的方法。
func allowHeader(group routeGroup) string {
	methods := registeredMethods(group.entries)
	parts := make([]string, 0, len(methods)+1)
	for _, method := range methods {
		parts = append(parts, method)
		if method == http.MethodGet && !group.streaming {
			parts = append(parts, http.MethodHead)
		}
	}
	return strings.Join(parts, ", ")
}

// methodNotAllowedMessage 返回 405 的错误说明。
//
// 文案由已注册方法集合统一推导（不展开 HEAD）：各接口不再逐条维护措辞。
func methodNotAllowedMessage(group routeGroup) string {
	return "该接口只支持 " + joinMethods(registeredMethods(group.entries)) + " 请求"
}

// registeredMethods 返回按固定顺序排列的已注册方法。
func registeredMethods(entries []RouteSpec) []string {
	registered := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		registered[entry.Method] = struct{}{}
	}
	methods := make([]string, 0, len(registered))
	for _, method := range methodOrder {
		if _, ok := registered[method]; ok {
			methods = append(methods, method)
			delete(registered, method)
		}
	}
	// 未知方法（生成期应已拒绝）按字典序追加，保证输出仍可重复。
	unknown := make([]string, 0, len(registered))
	for method := range registered {
		unknown = append(unknown, method)
	}
	sort.Strings(unknown)
	return append(methods, unknown...)
}

// joinMethods 按中文习惯连接方法名。
func joinMethods(methods []string) string {
	switch len(methods) {
	case 0:
		return ""
	case 1:
		return methods[0]
	case 2:
		return methods[0] + " 与 " + methods[1]
	default:
		last := len(methods) - 1
		return strings.Join(methods[:last], "、") + " 与 " + methods[last]
	}
}

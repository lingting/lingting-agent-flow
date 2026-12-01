package apikit

// API 是生成器产出的接口元数据（IR）。
//
// IR 只包含字符串与枚举，不包含 go/types 对象：Go Builder（路由注册代码）与 TypeScript
// Builder（SDK）消费同一份 IR，不各自扫描源码。字段按 p1.md §5.1 分组一次性定义，后续
// 小节只填值、不改结构；本小节只填充被接通接口与它引用到的类型。
type API struct {
	// Routes 是全部已声明的接口，按 Method + Path 稳定排序。
	Routes []Route
	// Types 是被路由引用到的类型图，按包路径 + 类型名稳定排序。
	Types []Type
	// Errors 是全局错误映射表，顺序即匹配顺序（不做排序：先匹配的规则优先）。
	//
	// 表是全局的：接口之间没有 (状态码, 错误码) 级差异，因此 IR 不为每个接口复制一份
	// 规则；若后续出现真实差异，再为 Route 增补接口级覆盖字段。
	Errors []ErrorRule
	// Codes 是服务端错误代码的全集，按取值稳定排序。
	//
	// 它是错误码的唯一清单：错误表只覆盖"哪些错误映射到哪个码"，兜底 404 / 405 与
	// OutcomeError 的结论码不经过表，因此不能从 Errors 反推全集。
	Codes []ErrorCode
}

// ErrorCode 是一个面向调用方的错误代码。
//
// 它不携带状态码：同一个取值可能对应多个状态码（internal_error 既用于未分类的 500，
// 也用于能力未装配的 503），一行一个状态码会把这份差异压平。
type ErrorCode struct {
	// Name 是 Go 侧导出常量名，例如 CodeNotFound。
	Name string
	// Value 是面向调用方的取值，例如 not_found。
	Value string
}

// Route 描述一条已声明的接口。
//
// 它覆盖 p1.md §5.1 的路由、参数、响应与装配四组字段；错误映射是全局表，见 API.Errors。
type Route struct {
	// ID 是稳定标识：Method + 空格 + Path 模板。
	ID string
	// Method 是 HTTP 方法（大写）。
	Method string
	// Path 是归一化后的路径模板，形如 /api/v1/roles/{roleID}。
	Path string
	// PathConstant 是路径表达式引用的包级常量名，字面量时为空。
	PathConstant string
	// HandlerType 是 Handler 接收者类型名。
	HandlerType string
	// HandlerMethod 是 Handler 方法名。
	HandlerMethod string
	// SourceFile 是声明所在的仓库相对路径。
	SourceFile string
	// SourceLine 是 @api 注释所在行号。
	SourceLine int
	// Annotation 是 @api 注释原文。
	Annotation string
	// Params 是 Handler 的参数（不含 context），顺序与签名一致。
	Params []Param
	// RouteResponse 是成功响应语义。
	RouteResponse RouteResponse
	// Assembly 是生成注册代码所需的装配信息。
	Assembly Assembly
}

// Param 是 Handler 的一个参数。
type Param struct {
	// Name 是 Handler 签名中的参数名。
	Name string
	// Source 是参数来源。
	Source ParamSource
	// GoType 是参数的 Go 类型引用。
	GoType TypeRef
	// Optional 表示请求体可以为空（仅对 body 生效）。
	Optional bool
	// Placeholder 是路径模板中的占位符名（仅对 path 生效）。
	Placeholder string
	// Fields 是结构体入参的字段列表（query / body / header / cookie）。
	Fields []Field
}

// ParamSource 是参数来源枚举。
type ParamSource string

// 参数来源取值。
const (
	// SourcePath 表示路径参数。
	SourcePath ParamSource = "path"
	// SourceQuery 表示查询参数。
	SourceQuery ParamSource = "query"
	// SourceBody 表示必填 JSON 请求体。
	SourceBody ParamSource = "body"
	// SourceOptionalBody 表示可选 JSON 请求体。
	SourceOptionalBody ParamSource = "optional_body"
	// SourceHeader 表示请求头参数。
	SourceHeader ParamSource = "header"
	// SourceCookie 表示 Cookie 参数。
	SourceCookie ParamSource = "cookie"
)

// RouteResponse 是成功响应语义。
type RouteResponse struct {
	// Status 是成功状态语义。
	Status ResponseStatus
	// Payload 是响应体类型引用；无响应体时为零值。
	Payload TypeRef
	// Streaming 表示响应是流式（SSE）。
	Streaming bool
}

// ResponseStatus 是成功状态语义枚举。
type ResponseStatus string

// 成功状态取值。
const (
	// StatusOK 表示固定 200。
	StatusOK ResponseStatus = "200"
	// StatusCreated 表示固定 201。
	StatusCreated ResponseStatus = "201"
	// StatusAccepted 表示固定 202。
	StatusAccepted ResponseStatus = "202"
	// StatusNoContent 表示固定 204。
	StatusNoContent ResponseStatus = "204"
	// StatusDual 表示同接口按真实状态返回 200 或 202。
	StatusDual ResponseStatus = "200-or-202"
	// StatusProbe 表示同接口按真实探测结论返回 200 或 503，两者载荷相同。
	//
	// 它与 StatusDual 的区别只在状态码取值集合：健康检查的 503 不是错误响应，响应体
	// 仍是真实的检查结果，因此不能归到错误映射表里。
	StatusProbe ResponseStatus = "200-or-503"
)

// Type 是类型图中的一个类型。
type Type struct {
	// Package 是包路径。
	Package string
	// Name 是类型名。
	Name string
	// Fields 是字段列表，顺序与声明一致。
	Fields []Field
}

// Field 是类型字段的对外契约。
//
// 同一结构在不同参数来源下的对外名字与含义不同：请求体字段按 json 标签，查询参数与请求头
// 参数按 query / header 标签。Source 记录字段属于哪一种，JSONName 记录它在该来源下的名字。
type Field struct {
	// Name 是 Go 字段名。
	Name string
	// JSONName 是对外字段名：请求体字段是 JSON 名，查询参数与请求头字段是标签名。
	JSONName string
	// GoType 是字段的 Go 类型原文，例如 time.Time、[]string、*string。
	GoType string
	// Type 是字段的准确类型引用。
	//
	// 没有它，TypeScript Builder 只能解析 GoType 字符串；字符串解析无法区分具名类型与基础
	// 类型，也无法展开容器元素，属于 p1.md §5.3 明令禁止的猜测。
	Type TypeRef
	// Options 是标签中的选项原文，例如 omitempty。
	Options string
	// Source 是字段的取值来源：json、query 或 header。
	Source string
	// Pointer 表示字段是指针。
	Pointer bool
	// Optional 表示字段可以被省略（指针 + omitempty 或零值 + omitempty）。
	Optional bool
	// Embedded 表示字段类型来自 domain 等被展开的外部包。
	Embedded bool
}

// ErrorRule 是错误映射表中的一条规则。
type ErrorRule struct {
	// Match 是匹配方式。
	Match ErrorMatch
	// Name 是被匹配的错误类别引用名：哨兵错误形如 app.ErrRoleNotFound，
	// 类型规则形如 app.EnvironmentInitError。
	Name string
	// Status 是对应的 HTTP 状态码。
	Status int
	// Code 是对应的错误代码。
	Code string
}

// ErrorMatch 是错误规则的匹配方式枚举。
type ErrorMatch string

// 匹配方式取值。
const (
	// ErrorMatchIs 表示按 errors.Is 匹配哨兵错误。
	ErrorMatchIs ErrorMatch = "is"
	// ErrorMatchType 表示按 errors.As 匹配错误类型。
	ErrorMatchType ErrorMatch = "type"
)

// Assembly 是生成注册代码所需的装配信息。
type Assembly struct {
	// HandlersField 是 Handlers 聚合中的字段名。
	HandlersField string
}

// TypeRef 是类型引用。
type TypeRef struct {
	// Kind 是类型种类。
	Kind TypeKind
	// Package 是包路径，基础类型为空。
	Package string
	// Name 是类型名，基础类型为类型名（string、int 等）。
	Name string
	// Pointer 表示引用的是指针类型。
	Pointer bool
	// Elem 是容器（切片 / Map 值）的元素类型。
	Elem *TypeRef
}

// TypeKind 是类型种类枚举。
type TypeKind string

// 类型种类取值。
const (
	// KindScalar 表示基础标量类型。
	KindScalar TypeKind = "scalar"
	// KindNamed 表示具名类型（含字符串别名与枚举）。
	KindNamed TypeKind = "named"
	// KindStruct 表示结构体。
	KindStruct TypeKind = "struct"
	// KindSlice 表示切片。
	KindSlice TypeKind = "slice"
	// KindMap 表示映射。
	KindMap TypeKind = "map"
	// KindTime 表示 time.Time。
	KindTime TypeKind = "time"
)

package apigen

import (
	"fmt"
	"go/types"

	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// markerParamSources 是标记类型名到参数来源的映射。
var markerParamSources = map[string]apikit.ParamSource{
	"Path":         apikit.SourcePath,
	"Query":        apikit.SourceQuery,
	"Body":         apikit.SourceBody,
	"OptionalBody": apikit.SourceOptionalBody,
	"Header":       apikit.SourceHeader,
	"Cookie":       apikit.SourceCookie,
}

// markerResponseStatuses 是响应标记类型名到状态语义的映射。
var markerResponseStatuses = map[string]apikit.ResponseStatus{
	// Success 是固定 200 的成功响应：与 Status 的 200/202 双状态语义区分开。
	"Success":  apikit.StatusOK,
	"Status":   apikit.StatusDual,
	"Created":  apikit.StatusCreated,
	"Accepted": apikit.StatusAccepted,
	// Probe 是探针响应：200 / 503 同载荷，状态码表达结论而不是成功/失败载荷。
	"Probe": apikit.StatusProbe,
}

// signatureIR 是签名解析结果。
type signatureIR struct {
	// params 是除 context 之外的参数。
	params []apikit.Param
	// response 是成功响应语义。
	response apikit.RouteResponse
}

// buildSignature 解析 Handler 签名。
//
// 签名必须表达全部输入输出：首参是 context.Context，其余参数只能是标记类型，返回值固定
// 为（响应标记类型, error）。不满足即生成失败，不做隐式转换。
func (b *builder) buildSignature(method handlerMethod) (signatureIR, []diagnostic) {
	problems := make([]diagnostic, 0)
	signature := method.signature
	params := signature.Params()
	if params.Len() == 0 || !isContextType(params.At(0).Type()) {
		problems = append(problems, b.problem(method, "Handler 签名", "第一个参数必须是 context.Context"))
	}
	parsed := make([]apikit.Param, 0, params.Len())
	for index := 1; index < params.Len(); index++ {
		variable := params.At(index)
		param, paramProblems := b.buildParam(method, variable)
		problems = append(problems, paramProblems...)
		if len(paramProblems) == 0 {
			parsed = append(parsed, param)
		}
	}
	response, responseProblems := b.buildResponse(method, signature.Results())
	problems = append(problems, responseProblems...)
	if len(problems) > 0 {
		return signatureIR{}, problems
	}
	return signatureIR{params: parsed, response: response}, nil
}

// buildParam 解析一个标记类型参数。
func (b *builder) buildParam(method handlerMethod, variable *types.Var) (apikit.Param, []diagnostic) {
	named, args := genericType(variable.Type())
	if named == nil || !isMarkerPackage(named.Obj().Pkg()) {
		return apikit.Param{}, []diagnostic{b.problem(
			method,
			"Handler 参数类型",
			fmt.Sprintf("参数 %s 的类型 %s 不在标记类型集合内", variable.Name(), types.TypeString(variable.Type(), nil)),
		)}
	}
	typeName := named.Obj().Name()
	source, ok := markerParamSources[typeName]
	if !ok {
		return apikit.Param{}, []diagnostic{b.problem(
			method,
			"Handler 参数类型",
			fmt.Sprintf("参数 %s 使用了未知标记类型 %s", variable.Name(), typeName),
		)}
	}
	if source == apikit.SourceCookie {
		return apikit.Param{}, []diagnostic{b.problem(
			method,
			"Handler 参数类型",
			"Cookie 参数解析尚未接入：当前没有接口使用 Cookie，解析运行时随第一个使用它的接口一起实现",
		)}
	}
	if len(args) != 1 {
		return apikit.Param{}, []diagnostic{b.problem(
			method,
			"Handler 参数类型",
			fmt.Sprintf("标记类型 %s 必须带一个类型参数", typeName),
		)}
	}
	typeRef, err := b.typeRef(args[0])
	if err != nil {
		return apikit.Param{}, []diagnostic{b.problem(
			method,
			"不可映射的参数类型",
			fmt.Sprintf("参数 %s: %v", variable.Name(), err),
		)}
	}
	param := apikit.Param{
		Name:     variable.Name(),
		Source:   source,
		GoType:   typeRef,
		Optional: source == apikit.SourceOptionalBody,
	}
	switch source {
	case apikit.SourcePath:
		if !isStringKind(args[0]) {
			return apikit.Param{}, []diagnostic{b.problem(
				method,
				"Path 参数类型",
				fmt.Sprintf("参数 %s 的 Path 类型必须是字符串型：非字符串路径参数的类型映射尚未定义", variable.Name()),
			)}
		}
		param.Placeholder = variable.Name()
	default:
		if typeRef.Kind != apikit.KindStruct {
			return apikit.Param{}, []diagnostic{b.problem(
				method,
				"参数结构体",
				fmt.Sprintf("参数 %s 的类型 %s 必须是结构体", variable.Name(), typeRef.Name),
			)}
		}
		fields, ok := b.fieldsOf(args[0])
		if !ok {
			return apikit.Param{}, []diagnostic{b.problem(
				method,
				"参数结构体",
				fmt.Sprintf("参数 %s 的类型 %s 没有解析出字段", variable.Name(), typeRef.Name),
			)}
		}
		param.Fields = fieldsOfSource(fields, source)
		if len(param.Fields) == 0 {
			return apikit.Param{}, []diagnostic{b.problem(
				method,
				"参数结构体",
				fmt.Sprintf(
					"参数 %s 的类型 %s 没有带 %s 标签的字段",
					variable.Name(),
					typeRef.Name,
					fieldTagFor(source),
				),
			)}
		}
	}
	return param, nil
}

// fieldsOfSource 返回属于指定参数来源的字段。
//
// 同一个结构可能同时带多种标签（例如带 json 与 query），参数来源决定哪一组是对外契约：
// Body 只取 json 字段，Query 只取 query 字段，Header 只取 header 字段。
func fieldsOfSource(fields []apikit.Field, source apikit.ParamSource) []apikit.Field {
	tag := fieldTagFor(source)
	if tag == "" {
		return fields
	}
	selected := make([]apikit.Field, 0, len(fields))
	for _, field := range fields {
		if field.Source == tag {
			selected = append(selected, field)
		}
	}
	return selected
}

// fieldTagFor 返回参数来源对应的字段标签名。
func fieldTagFor(source apikit.ParamSource) string {
	switch source {
	case apikit.SourceQuery:
		return "query"
	case apikit.SourceHeader:
		return "header"
	default:
		return "json"
	}
}

// buildResponse 解析返回值。
func (b *builder) buildResponse(method handlerMethod, results *types.Tuple) (apikit.RouteResponse, []diagnostic) {
	if results.Len() != 2 || !isErrorType(results.At(1).Type()) {
		return apikit.RouteResponse{}, []diagnostic{b.problem(
			method,
			"Handler 返回值",
			"返回值必须是（响应标记类型, error）",
		)}
	}
	named, args := genericType(results.At(0).Type())
	if named == nil || !isMarkerPackage(named.Obj().Pkg()) {
		return apikit.RouteResponse{}, []diagnostic{b.problem(
			method,
			"Handler 返回值",
			fmt.Sprintf("返回类型 %s 不是响应标记类型", types.TypeString(results.At(0).Type(), nil)),
		)}
	}
	name := named.Obj().Name()
	if name == "NoContent" {
		return apikit.RouteResponse{Status: apikit.StatusNoContent}, nil
	}
	// 流式响应：状态固定 200（建立连接时写出一次），载荷类型即单帧 data 的 JSON 形状。
	if name == "EventStream" {
		if len(args) != 1 {
			return apikit.RouteResponse{}, []diagnostic{b.problem(
				method,
				"Handler 返回值",
				fmt.Sprintf("响应标记类型 %s 必须带一个类型参数", name),
			)}
		}
		frame, err := b.typeRef(args[0])
		if err != nil {
			return apikit.RouteResponse{}, []diagnostic{b.problem(
				method,
				"不可映射的响应类型",
				err.Error(),
			)}
		}
		return apikit.RouteResponse{
			Status:    apikit.StatusOK,
			Streaming: true,
			Payload:   frame,
		}, nil
	}
	status, ok := markerResponseStatuses[name]
	if !ok {
		return apikit.RouteResponse{}, []diagnostic{b.problem(
			method,
			"Handler 返回值",
			fmt.Sprintf("未知响应标记类型 %s", name),
		)}
	}
	if len(args) != 1 {
		return apikit.RouteResponse{}, []diagnostic{b.problem(
			method,
			"Handler 返回值",
			fmt.Sprintf("响应标记类型 %s 必须带一个类型参数", name),
		)}
	}
	payload, err := b.typeRef(args[0])
	if err != nil {
		return apikit.RouteResponse{}, []diagnostic{b.problem(
			method,
			"不可映射的响应类型",
			err.Error(),
		)}
	}
	return apikit.RouteResponse{Status: status, Payload: payload}, nil
}

// genericType 返回具名类型与它的类型实参。
func genericType(target types.Type) (*types.Named, []types.Type) {
	named, ok := target.(*types.Named)
	if !ok {
		return nil, nil
	}
	typeArguments := named.TypeArgs()
	args := make([]types.Type, 0, typeArguments.Len())
	for index := 0; index < typeArguments.Len(); index++ {
		args = append(args, typeArguments.At(index))
	}
	return named, args
}

// isMarkerPackage 判断对象是否定义在标记类型包内。
func isMarkerPackage(pkg *types.Package) bool {
	return pkg != nil && pkg.Path() == markerPackage
}

// isContextType 判断类型是否为 context.Context。
func isContextType(target types.Type) bool {
	named, ok := target.(*types.Named)
	if !ok {
		return false
	}
	object := named.Obj()
	return object.Pkg() != nil && object.Pkg().Path() == "context" && object.Name() == "Context"
}

// isErrorType 判断类型是否为内置 error。
func isErrorType(target types.Type) bool {
	return types.Identical(target, types.Universe.Lookup("error").Type())
}

// isStringKind 判断类型是否为字符串型（含字符串别名）。
func isStringKind(target types.Type) bool {
	basic, ok := target.Underlying().(*types.Basic)
	return ok && basic.Info()&types.IsString != 0
}

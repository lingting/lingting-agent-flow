package apigen

import (
	"fmt"
	"go/token"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// builder 持有一次生成过程的状态。
type builder struct {
	// root 是仓库根目录。
	root string
	// loaded 是被扫描的 Handler 包。
	loaded *packages.Package
	// fset 是文件位置表。
	fset *token.FileSet
	// types 是展开后的类型图。
	types map[typeKey]apikit.Type
	// warnings 是生成期告警（不阻断生成）。
	warnings []string
	// overrides 是字段类型覆盖：类型名.字段名 → 真实类型引用。
	overrides map[string]apikit.TypeRef
	// usedOverrides 记录被真正命中的覆盖键，用于发现失效声明。
	usedOverrides map[string]struct{}
}

// newBuilder 构造生成器状态。
func newBuilder(root string, loaded *packages.Package) *builder {
	return &builder{
		root:          root,
		loaded:        loaded,
		fset:          loaded.Fset,
		types:         make(map[typeKey]apikit.Type),
		overrides:     make(map[string]apikit.TypeRef),
		usedOverrides: make(map[string]struct{}),
	}
}

// Build 加载、扫描、校验并构建 IR。
//
// 返回的告警不阻断生成（例如 omitempty 对 time.Time 不生效），问题列表则必须为空，
// 否则不得写出任何生成物。
func Build(root string) (apikit.API, []string, []diagnostic, error) {
	loaded, err := Load(root)
	if err != nil {
		return apikit.API{}, nil, nil, err
	}
	return buildAPI(root, loaded)
}

// buildAPI 在已加载的包上构建 IR。
func buildAPI(root string, loaded *packages.Package) (apikit.API, []string, []diagnostic, error) {
	methods, problems := Scan(root, loaded)
	builder := newBuilder(root, loaded)
	// 覆盖声明先解析：字段展开时要按 "类型名.字段名" 查表，把不可映射字段指向真实类型。
	declaredOverrides, overrideProblems := builder.extractTypeOverrides()
	problems = append(problems, overrideProblems...)
	if len(overrideProblems) == 0 {
		resolved, resolveProblems := builder.resolveOverrides(declaredOverrides)
		problems = append(problems, resolveProblems...)
		builder.overrides = resolved
	}
	routes := make([]apikit.Route, 0, len(methods))
	declared := make(map[string]handlerMethod, len(methods))
	for _, method := range methods {
		route, routeProblems := builder.buildRoute(method)
		problems = append(problems, routeProblems...)
		if len(routeProblems) > 0 {
			continue
		}
		if previous, ok := declared[route.ID]; ok {
			problems = append(problems, builder.problem(
				method,
				"重复的接口声明",
				fmt.Sprintf("%s 已由 %s.%s 声明", route.ID, previous.receiver, previous.name),
			))
			continue
		}
		declared[route.ID] = method
		routes = append(routes, route)
	}
	sort.Slice(routes, func(left, right int) bool {
		return routes[left].ID < routes[right].ID
	})
	problems = append(problems, builder.unusedOverrideProblems()...)
	// 错误映射表是全局的：与路由不同，它保持声明顺序（顺序即匹配顺序）。
	// 错误映射表是全局的：与路由不同，它保持声明顺序（顺序即匹配顺序）。
	rules, ruleProblems := builder.extractErrorRules()
	problems = append(problems, ruleProblems...)
	// 错误代码全集独立于错误表：兜底 404 / 405 与执行结论码都不经过表。
	codes, codeProblems := builder.extractErrorCodes()
	problems = append(problems, codeProblems...)
	sortProblems(problems)
	return apikit.API{
		Routes: routes,
		Types:  builder.sortedTypes(),
		Errors: rules,
		Codes:  codes,
	}, builder.sortedWarnings(), problems, nil
}

// problem 构造一条方法级诊断。
func (b *builder) problem(method handlerMethod, rule string, detail string) diagnostic {
	return diagnostic{file: method.file, line: method.directive.line, rule: rule, detail: detail}
}

// buildRoute 构建一条路由的 IR。
func (b *builder) buildRoute(method handlerMethod) (apikit.Route, []diagnostic) {
	signature, problems := b.buildSignature(method)
	if len(problems) > 0 {
		return apikit.Route{}, problems
	}
	problems = append(problems, b.checkPlaceholders(method, signature.params)...)
	handlersField := strings.TrimSuffix(method.receiver, "Handler")
	if handlersField == "" || handlersField == method.receiver {
		problems = append(problems, b.problem(
			method,
			"Handler 接收者命名",
			fmt.Sprintf("接收者 %s 必须以 Handler 结尾，才能映射到 Handlers 聚合字段", method.receiver),
		))
	}
	if len(problems) > 0 {
		return apikit.Route{}, problems
	}
	return apikit.Route{
		ID:            method.directive.method + " " + method.directive.path,
		Method:        method.directive.method,
		Path:          method.directive.path,
		PathConstant:  method.directive.pathConstant,
		HandlerType:   method.receiver,
		HandlerMethod: method.name,
		SourceFile:    method.file,
		SourceLine:    method.directive.line,
		Annotation:    method.directive.raw,
		Params:        signature.params,
		RouteResponse: signature.response,
		Assembly:      apikit.Assembly{HandlersField: handlersField},
	}, nil
}

// checkPlaceholders 校验路径占位符与 Path 参数一一对应。
func (b *builder) checkPlaceholders(method handlerMethod, params []apikit.Param) []diagnostic {
	expected := placeholders(method.directive.path)
	problems := make([]diagnostic, 0)
	seen := make(map[string]struct{}, len(expected))
	for _, name := range expected {
		if _, ok := seen[name]; ok {
			problems = append(problems, b.problem(
				method,
				"重复的路径占位符",
				fmt.Sprintf("占位符 {%s} 在路径中出现多次", name),
			))
		}
		seen[name] = struct{}{}
	}
	actual := make([]string, 0, len(params))
	for _, param := range params {
		if param.Source == apikit.SourcePath {
			actual = append(actual, param.Placeholder)
		}
	}
	if len(expected) != len(actual) {
		problems = append(problems, b.problem(
			method,
			"Path 参数与占位符不匹配",
			fmt.Sprintf("路径有 %d 个占位符 %v，签名有 %d 个 Path 参数 %v", len(expected), expected, len(actual), actual),
		))
		return problems
	}
	for index := range expected {
		if expected[index] != actual[index] {
			problems = append(problems, b.problem(
				method,
				"Path 参数与占位符不匹配",
				fmt.Sprintf(
					"第 %d 个占位符是 {%s}，对应参数是 %s：名称与顺序必须一致",
					index+1,
					expected[index],
					actual[index],
				),
			))
			return problems
		}
	}
	return problems
}

// sortedTypes 返回稳定排序后的类型图。
func (b *builder) sortedTypes() []apikit.Type {
	keys := make([]typeKey, 0, len(b.types))
	for key := range b.types {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(left, right int) bool {
		if keys[left].pkg != keys[right].pkg {
			return keys[left].pkg < keys[right].pkg
		}
		return keys[left].name < keys[right].name
	})
	types := make([]apikit.Type, 0, len(keys))
	for _, key := range keys {
		types = append(types, b.types[key])
	}
	return types
}

// sortedWarnings 返回稳定排序后的告警。
func (b *builder) sortedWarnings() []string {
	warnings := append([]string(nil), b.warnings...)
	sort.Strings(warnings)
	return warnings
}

// sortProblems 按文件与行号稳定排序问题列表。
func sortProblems(problems []diagnostic) {
	sort.Slice(problems, func(left, right int) bool {
		if problems[left].file != problems[right].file {
			return problems[left].file < problems[right].file
		}
		if problems[left].line != problems[right].line {
			return problems[left].line < problems[right].line
		}
		return problems[left].rule < problems[right].rule
	})
}

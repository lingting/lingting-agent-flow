package apigen

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// directivePrefix 是路由声明注解的前缀。
const directivePrefix = "@api"

// supportedMethods 是允许声明的 HTTP 方法。
//
// HEAD 与 OPTIONS 不在其中：GET 模式由标准库同时匹配 HEAD，显式声明 HEAD 会与 GET 冲突。
var supportedMethods = map[string]struct{}{
	http.MethodGet:    {},
	http.MethodPost:   {},
	http.MethodPut:    {},
	http.MethodPatch:  {},
	http.MethodDelete: {},
}

// pathPattern 校验路径模板：必须以 /api/v1 开头，只允许字面量段与 {name} 占位符段。
//
// 两种段都带前导 /：占位符段是"/{name}"，占位符不与前一段粘连。
var pathPattern = regexp.MustCompile(`^/api/v1(/[^/{}]+|/\{[A-Za-z_][A-Za-z0-9_]*\})+$`)

// placeholderPattern 提取路径模板中的占位符名。
var placeholderPattern = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// diagnostic 是一条生成期问题。
//
// 输出形式固定为 "<文件>:<行>: <规则>: <细节>"：一次生成输出全部问题，调用方不需要
// 反复试错。
type diagnostic struct {
	file   string
	line   int
	rule   string
	detail string
}

// String 返回格式化后的诊断信息。
func (d diagnostic) String() string {
	return fmt.Sprintf("%s:%d: %s: %s", d.file, d.line, d.rule, d.detail)
}

// directive 是一条 @api 路由声明。
type directive struct {
	// method 是 HTTP 方法。
	method string
	// path 是归一化后的完整路径模板。
	path string
	// pathConstant 是路径表达式引用的包级常量名，字面量时为空。
	pathConstant string
	// raw 是注释原文。
	raw string
	// line 是注释所在行号。
	line int
}

// parseDirectives 解析方法上的 @api 声明。
//
// 一个方法只允许一条声明；同一路径的多个方法必须写成多个方法，而不是一条声明里写多个方法。
func parseDirectives(
	pkg *types.Package,
	group *ast.CommentGroup,
	file string,
	fset *token.FileSet,
) ([]directive, []diagnostic) {
	directives := make([]directive, 0, 1)
	problems := make([]diagnostic, 0)
	for _, comment := range group.List {
		text, ok := directiveText(comment.Text)
		if !ok {
			continue
		}
		line := fset.Position(comment.Pos()).Line
		parsed, parseProblems := parseDirective(pkg, text, line, file)
		problems = append(problems, parseProblems...)
		if len(parseProblems) == 0 {
			directives = append(directives, parsed)
		}
	}
	return directives, problems
}

// directiveText 提取注释中的 @api 声明文本。
func directiveText(comment string) (string, bool) {
	text := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(comment), "//"))
	if !strings.HasPrefix(text, directivePrefix) {
		return "", false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(text, directivePrefix))
	if rest == "" {
		return "", true
	}
	return text, true
}

// parseDirective 解析单条 @api 声明。
func parseDirective(pkg *types.Package, text string, line int, file string) (directive, []diagnostic) {
	rest := strings.TrimSpace(strings.TrimPrefix(text, directivePrefix))
	fields := strings.Fields(rest)
	if len(fields) < 2 {
		return directive{}, []diagnostic{{
			file:   file,
			line:   line,
			rule:   "@api 声明格式",
			detail: "应为 // @api METHOD PATH",
		}}
	}
	method := fields[0]
	if _, ok := supportedMethods[method]; !ok {
		return directive{}, []diagnostic{{
			file:   file,
			line:   line,
			rule:   "不支持的 HTTP 方法",
			detail: method,
		}}
	}
	expression := strings.TrimSpace(strings.TrimPrefix(rest, method))
	path, pathConstant, err := evalPathExpression(pkg, expression)
	if err != nil {
		return directive{}, []diagnostic{{
			file:   file,
			line:   line,
			rule:   "路径表达式求值失败",
			detail: err.Error(),
		}}
	}
	if !pathPattern.MatchString(path) {
		return directive{}, []diagnostic{{
			file:   file,
			line:   line,
			rule:   "非法的接口路径",
			detail: fmt.Sprintf("%s 必须以 /api/v1 开头且只包含字面量段与 {name} 占位符", path),
		}}
	}
	return directive{method: method, path: path, pathConstant: pathConstant, raw: text, line: line}, nil
}

// evalPathExpression 求值路径表达式。
//
// 只允许字符串字面量、包内字符串常量以及它们的 + 拼接：路径在生成期就必须是确定的
// 字面量，运行期拼接会让路由表无法静态校验。
func evalPathExpression(pkg *types.Package, text string) (string, string, error) {
	expression, err := parser.ParseExpr(text)
	if err != nil {
		return "", "", fmt.Errorf("无法解析 %q", text)
	}
	return evalPathNode(pkg, expression)
}

// evalPathNode 递归求值路径表达式节点。
func evalPathNode(pkg *types.Package, expression ast.Expr) (string, string, error) {
	switch node := expression.(type) {
	case *ast.BasicLit:
		if node.Kind != token.STRING {
			return "", "", fmt.Errorf("路径片段只能是字符串字面量或包内字符串常量")
		}
		value, err := strconv.Unquote(node.Value)
		if err != nil {
			return "", "", fmt.Errorf("路径字面量无法解析: %w", err)
		}
		return value, "", nil
	case *ast.Ident:
		constantValue, err := packageConstant(pkg, node.Name)
		if err != nil {
			return "", "", err
		}
		return constantValue, node.Name, nil
	case *ast.ParenExpr:
		return evalPathNode(pkg, node.X)
	case *ast.BinaryExpr:
		if node.Op != token.ADD {
			return "", "", fmt.Errorf("路径只允许使用 + 拼接")
		}
		left, leftConstant, err := evalPathNode(pkg, node.X)
		if err != nil {
			return "", "", err
		}
		right, rightConstant, err := evalPathNode(pkg, node.Y)
		if err != nil {
			return "", "", err
		}
		constantName := leftConstant
		if constantName == "" {
			constantName = rightConstant
		}
		return left + right, constantName, nil
	default:
		return "", "", fmt.Errorf("路径片段只能是字符串字面量或包内字符串常量")
	}
}

// packageConstant 求值包级字符串常量。
func packageConstant(pkg *types.Package, name string) (string, error) {
	object := pkg.Scope().Lookup(name)
	if object == nil {
		return "", fmt.Errorf("路径常量 %s 不存在", name)
	}
	constantObject, ok := object.(*types.Const)
	if !ok || constantObject.Val().Kind() != constant.String {
		return "", fmt.Errorf("%s 不是字符串常量", name)
	}
	return constant.StringVal(constantObject.Val()), nil
}

// placeholders 提取路径模板中的占位符名，顺序即出现顺序。
func placeholders(path string) []string {
	matches := placeholderPattern.FindAllStringSubmatch(path, -1)
	names := make([]string, 0, len(matches))
	for _, match := range matches {
		names = append(names, match[1])
	}
	return names
}

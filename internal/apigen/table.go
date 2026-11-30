package apigen

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"

	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// errorTableFunction 是错误映射表的声明入口名。
const errorTableFunction = "NewErrorTable"

// extractErrorRules 从错误映射表的字面量声明中提取规则。
//
// 运行期表与 IR 共用同一份声明：表只写在 internal/httpapi，生成器按 go/types 求值读出
// 规则，不在生成器里另建一份配置。规则顺序即匹配顺序，因此提取结果保持声明顺序，不排序。
func (b *builder) extractErrorRules() ([]apikit.ErrorRule, []diagnostic) {
	function, file := b.findErrorTable()
	if function == nil {
		return nil, []diagnostic{{
			file:   handlerPackage,
			line:   1,
			rule:   "错误映射表缺失",
			detail: "没有找到 func " + errorTableFunction + "() *apikit.ErrorTable",
		}}
	}
	call := errorTableCall(b.loaded.TypesInfo, function.Body)
	if call == nil || len(call.Args) != 1 {
		return nil, []diagnostic{b.nodeProblem(
			file,
			function,
			"错误映射表声明无效",
			"函数体内必须只调用 apikit.NewErrorTable(规则字面量)",
		)}
	}
	literal, ok := call.Args[0].(*ast.CompositeLit)
	if !ok {
		return nil, []diagnostic{b.nodeProblem(
			file,
			call.Args[0],
			"错误映射表声明无效",
			"apikit.NewErrorTable 的参数必须是规则字面量",
		)}
	}
	rules := make([]apikit.ErrorRule, 0, len(literal.Elts))
	problems := make([]diagnostic, 0)
	for _, element := range literal.Elts {
		composite, ok := element.(*ast.CompositeLit)
		if !ok {
			problems = append(problems, b.nodeProblem(
				file,
				element,
				"错误规则声明无效",
				"规则必须是字面量",
			))
			continue
		}
		rule, ruleProblems := b.buildErrorRule(file, composite)
		problems = append(problems, ruleProblems...)
		if len(ruleProblems) == 0 {
			rules = append(rules, rule)
		}
	}
	if len(rules) == 0 && len(problems) == 0 {
		problems = append(problems, b.nodeProblem(
			file,
			function,
			"错误映射表为空",
			"至少声明一条规则：空表会把所有错误都当成内部错误",
		))
	}
	return rules, problems
}

// findErrorTable 返回错误映射表的声明及其所在文件。
func (b *builder) findErrorTable() (*ast.FuncDecl, string) {
	for _, file := range b.loaded.Syntax {
		relative := relativePath(b.root, b.fset.Position(file.Pos()).Filename)
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Recv != nil || function.Name.Name != errorTableFunction {
				continue
			}
			return function, relative
		}
	}
	return nil, ""
}

// errorTableCall 在函数体内找到 apikit.NewErrorTable 的调用。
func errorTableCall(info *types.Info, body *ast.BlockStmt) *ast.CallExpr {
	return errorTableCallNamed(info, body, errorTableFunction)
}

// errorTableCallNamed 在函数体内找到指定名字的 apikit 包函数调用。
//
// 错误映射表与类型覆盖表共用同一段查找逻辑：两者的声明形态都是"函数体内只调用一次
// apikit 的构造函数，参数是规则字面量"，因此不需要第二套 AST 遍历。
func errorTableCallNamed(info *types.Info, body *ast.BlockStmt, functionName string) *ast.CallExpr {
	if body == nil {
		return nil
	}
	var found *ast.CallExpr
	ast.Inspect(body, func(node ast.Node) bool {
		if found != nil {
			return false
		}
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		object, ok := info.Uses[selector.Sel].(*types.Func)
		if !ok || object.Pkg() == nil {
			return true
		}
		if object.Pkg().Path() == markerPackage && object.Name() == functionName {
			found = call
			return false
		}
		return true
	})
	return found
}

// buildErrorRule 解析一条规则字面量。
func (b *builder) buildErrorRule(file string, literal *ast.CompositeLit) (apikit.ErrorRule, []diagnostic) {
	rule := apikit.ErrorRule{}
	problems := make([]diagnostic, 0)
	for _, element := range literal.Elts {
		pair, ok := element.(*ast.KeyValueExpr)
		if !ok {
			problems = append(problems, b.nodeProblem(file, element, "错误规则声明无效", "字段必须写成 名称: 值"))
			continue
		}
		key, ok := pair.Key.(*ast.Ident)
		if !ok {
			problems = append(problems, b.nodeProblem(file, element, "错误规则声明无效", "字段名必须是标识符"))
			continue
		}
		match, detail := b.errorRuleField(rule.Match, key.Name)
		if detail != "" {
			problems = append(problems, b.nodeProblem(file, element, "错误规则声明无效", detail))
			continue
		}
		b.applyErrorRuleField(&rule, key.Name, pair.Value)
		rule.Match = match
	}
	problems = append(problems, b.checkErrorRule(file, literal, rule)...)
	return rule, problems
}

// errorRuleField 校验字段名并返回该字段对应的匹配方式。
//
// 匹配方式是字段决定的：Err 按 errors.Is，Type 按 errors.As；二者互斥。
func (b *builder) errorRuleField(
	current apikit.ErrorMatch,
	name string,
) (apikit.ErrorMatch, string) {
	switch name {
	case "Err":
		if current == apikit.ErrorMatchType {
			return current, "一条规则只能声明 Err 或 Type 之一"
		}
		return apikit.ErrorMatchIs, ""
	case "Type":
		if current == apikit.ErrorMatchIs {
			return current, "一条规则只能声明 Err 或 Type 之一"
		}
		return apikit.ErrorMatchType, ""
	case "Status", "Code":
		return current, ""
	default:
		return current, fmt.Sprintf("未知字段 %s：只允许 Err、Type、Status、Code", name)
	}
}

// applyErrorRuleField 把字段值写入规则；值不合法时留空，由 checkErrorRule 报告。
func (b *builder) applyErrorRuleField(rule *apikit.ErrorRule, name string, value ast.Expr) {
	switch name {
	case "Err":
		if object, err := b.objectName(value); err == nil {
			rule.Name = object
		}
	case "Type":
		if name, err := b.typeObjectName(value); err == nil {
			rule.Name = name
		}
	case "Status":
		if status, err := b.intConstant(value); err == nil {
			rule.Status = status
		}
	case "Code":
		if code, err := b.stringConstant(value); err == nil {
			rule.Code = code
		}
	}
}

// checkErrorRule 报告规则中缺失或无法求值的字段。
func (b *builder) checkErrorRule(
	file string,
	literal *ast.CompositeLit,
	rule apikit.ErrorRule,
) []diagnostic {
	problems := make([]diagnostic, 0)
	if rule.Name == "" {
		problems = append(problems, b.nodeProblem(
			file,
			literal,
			"错误规则声明无效",
			"Err 或 Type 必须引用包级错误标识（例如 app.ErrRoleNotFound）或具名错误类型",
		))
	}
	if rule.Status == 0 {
		problems = append(problems, b.nodeProblem(file, literal, "错误规则声明无效", "Status 必须是常量状态码"))
	}
	if rule.Code == "" {
		problems = append(problems, b.nodeProblem(file, literal, "错误规则声明无效", "Code 必须是常量错误码"))
	}
	return problems
}

// objectName 返回包级对象在 IR 中的引用名，例如 app.ErrRoleNotFound。
func (b *builder) objectName(expression ast.Expr) (string, error) {
	selector, ok := expression.(*ast.SelectorExpr)
	if !ok {
		return "", fmt.Errorf("必须写成 包名.标识符")
	}
	object := b.loaded.TypesInfo.Uses[selector.Sel]
	if object == nil || object.Pkg() == nil {
		return "", fmt.Errorf("无法解析对象 %s", selector.Sel.Name)
	}
	return object.Pkg().Name() + "." + object.Name(), nil
}

// typeObjectName 返回错误类型在 IR 中的引用名，例如 app.EnvironmentInitError。
func (b *builder) typeObjectName(expression ast.Expr) (string, error) {
	target := b.loaded.TypesInfo.TypeOf(expression)
	if target == nil {
		return "", fmt.Errorf("无法解析类型")
	}
	if pointer, ok := target.(*types.Pointer); ok {
		target = pointer.Elem()
	}
	named, ok := target.(*types.Named)
	if !ok {
		return "", fmt.Errorf("类型规则必须使用具名错误类型")
	}
	object := named.Obj()
	if object.Pkg() == nil {
		return "", fmt.Errorf("类型规则必须使用具名错误类型")
	}
	return object.Pkg().Name() + "." + object.Name(), nil
}

// intConstant 求值整型常量。
func (b *builder) intConstant(expression ast.Expr) (int, error) {
	value, err := b.constValue(expression)
	if err != nil {
		return 0, err
	}
	number, ok := constant.Int64Val(value)
	if !ok {
		return 0, fmt.Errorf("状态码必须是整数常量")
	}
	return int(number), nil
}

// stringConstant 求值字符串常量。
func (b *builder) stringConstant(expression ast.Expr) (string, error) {
	value, err := b.constValue(expression)
	if err != nil {
		return "", err
	}
	return constant.StringVal(value), nil
}

// constValue 返回表达式的常量值。
func (b *builder) constValue(expression ast.Expr) (constant.Value, error) {
	typed, ok := b.loaded.TypesInfo.Types[expression]
	if !ok || typed.Value == nil {
		return nil, fmt.Errorf("不是常量表达式")
	}
	return typed.Value, nil
}

// nodeProblem 构造一个按节点定位的诊断。
func (b *builder) nodeProblem(file string, node ast.Node, rule string, detail string) diagnostic {
	line := 1
	if node != nil {
		line = b.fset.Position(node.Pos()).Line
	}
	return diagnostic{file: file, line: line, rule: rule, detail: detail}
}

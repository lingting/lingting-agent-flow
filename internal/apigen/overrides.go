package apigen

import (
	"fmt"
	"go/ast"
	"go/types"

	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// overrideTableFunction 是类型覆盖声明的入口名。
const overrideTableFunction = "APITypeOverrides"

// typeOverride 是一条类型覆盖声明。
//
// 它是生成期的概念，不进入 IR：覆盖只影响生成出来的类型引用，运行期没有任何地方读它。
type typeOverride struct {
	// Field 是被覆盖的字段，写法为 类型名.字段名。
	Field string
	// Type 是字段的真实类型引用名，写法为 包名.类型名。
	Type string
}

// extractTypeOverrides 从类型覆盖声明的字面量中提取覆盖规则。
//
// 声明缺失不视为错误：没有不可映射字段时不需要覆盖表。声明存在但内容非法（字段名或类型名
// 写法不对、目标类型不存在）一律生成失败，不做静默跳过。
func (b *builder) extractTypeOverrides() ([]typeOverride, []diagnostic) {
	function, file := b.findOverrideTable()
	if function == nil {
		return nil, nil
	}
	literal := returnLiteral(function.Body)
	if literal == nil {
		return nil, []diagnostic{b.nodeProblem(
			file,
			function,
			"类型覆盖声明无效",
			"函数体必须只有一条 return 语句，返回规则字面量",
		)}
	}
	overrides := make([]typeOverride, 0, len(literal.Elts))
	problems := make([]diagnostic, 0)
	for _, element := range literal.Elts {
		composite, ok := element.(*ast.CompositeLit)
		if !ok {
			problems = append(problems, b.nodeProblem(file, element, "类型覆盖声明无效", "规则必须是字面量"))
			continue
		}
		override, overrideProblems := b.buildTypeOverride(file, composite)
		problems = append(problems, overrideProblems...)
		if len(overrideProblems) == 0 {
			overrides = append(overrides, override)
		}
	}
	return overrides, problems
}

// returnLiteral 返回函数体唯一 return 语句里的复合字面量。
//
// 声明形态与错误映射表一致：函数体只有一条 return，返回规则字面量。这样生成器读到的就是
// 开发者写的那份声明本身，不需要在别处维护第二份配置。
func returnLiteral(body *ast.BlockStmt) *ast.CompositeLit {
	if body == nil || len(body.List) != 1 {
		return nil
	}
	statement, ok := body.List[0].(*ast.ReturnStmt)
	if !ok || len(statement.Results) != 1 {
		return nil
	}
	literal, ok := statement.Results[0].(*ast.CompositeLit)
	if !ok {
		return nil
	}
	return literal
}

// findOverrideTable 返回类型覆盖声明的所在位置。
func (b *builder) findOverrideTable() (*ast.FuncDecl, string) {
	for _, file := range b.loaded.Syntax {
		relative := relativePath(b.root, b.fset.Position(file.Pos()).Filename)
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Recv != nil || function.Name.Name != overrideTableFunction {
				continue
			}
			return function, relative
		}
	}
	return nil, ""
}

// buildTypeOverride 解析一条覆盖规则字面量。
func (b *builder) buildTypeOverride(
	file string,
	literal *ast.CompositeLit,
) (typeOverride, []diagnostic) {
	override := typeOverride{}
	problems := make([]diagnostic, 0)
	for _, element := range literal.Elts {
		pair, ok := element.(*ast.KeyValueExpr)
		if !ok {
			problems = append(problems, b.nodeProblem(file, element, "类型覆盖声明无效", "字段必须写成 名称: 值"))
			continue
		}
		key, ok := pair.Key.(*ast.Ident)
		if !ok {
			problems = append(problems, b.nodeProblem(file, element, "类型覆盖声明无效", "字段名必须是标识符"))
			continue
		}
		value, err := b.stringConstant(pair.Value)
		if err != nil {
			problems = append(problems, b.nodeProblem(file, pair.Value, "类型覆盖声明无效", key.Name+" 必须是字符串常量"))
			continue
		}
		switch key.Name {
		case "Field":
			override.Field = value
		case "Type":
			override.Type = value
		default:
			problems = append(problems, b.nodeProblem(
				file,
				element,
				"类型覆盖声明无效",
				fmt.Sprintf("未知字段 %s：只允许 Field 与 Type", key.Name),
			))
		}
	}
	if override.Field == "" {
		problems = append(problems, b.nodeProblem(file, literal, "类型覆盖声明无效", "Field 必须指明 类型名.字段名"))
	}
	if override.Type == "" {
		problems = append(problems, b.nodeProblem(file, literal, "类型覆盖声明无效", "Type 必须指明 包名.类型名"))
	}
	return override, problems
}

// resolveOverrides 把覆盖规则解析成"类型名.字段名 → 类型引用"的映射。
//
// 目标类型必须是可映射的具名结构体：覆盖的作用是补上 Go 侧没有表达的字段结构，指向一个
// 不可映射的类型等于把问题藏起来。
func (b *builder) resolveOverrides(
	overrides []typeOverride,
) (map[string]apikit.TypeRef, []diagnostic) {
	resolved := make(map[string]apikit.TypeRef, len(overrides))
	problems := make([]diagnostic, 0)
	for _, override := range overrides {
		if _, ok := resolved[override.Field]; ok {
			problems = append(problems, diagnostic{
				file:   handlerPackage,
				line:   1,
				rule:   "重复的类型覆盖",
				detail: override.Field + " 被声明了多次",
			})
			continue
		}
		target := b.lookupOverrideTarget(override.Type)
		if target == nil {
			problems = append(problems, diagnostic{
				file:   handlerPackage,
				line:   1,
				rule:   "类型覆盖目标不存在",
				detail: fmt.Sprintf("%s 指向的 %s 无法解析", override.Field, override.Type),
			})
			continue
		}
		ref, err := b.typeRef(target)
		if err != nil {
			problems = append(problems, diagnostic{
				file:   handlerPackage,
				line:   1,
				rule:   "类型覆盖目标不可映射",
				detail: fmt.Sprintf("%s: %v", override.Field, err),
			})
			continue
		}
		if ref.Kind != apikit.KindStruct {
			problems = append(problems, diagnostic{
				file:   handlerPackage,
				line:   1,
				rule:   "类型覆盖目标不可映射",
				detail: fmt.Sprintf("%s 指向的 %s 不是具名结构体", override.Field, override.Type),
			})
			continue
		}
		resolved[override.Field] = ref
	}
	return resolved, problems
}

// lookupOverrideTarget 按 包名.类型名 找到目标类型。
//
// 只在本包与已加载的导入包里查找：覆盖指向的是真实 DTO 类型，不接受任意字符串。
func (b *builder) lookupOverrideTarget(target string) types.Type {
	packageName, typeName, ok := splitQualifiedName(target)
	if !ok {
		return nil
	}
	for _, candidate := range b.loaded.Imports {
		if candidate.Types == nil || candidate.Types.Name() != packageName {
			continue
		}
		if object := candidate.Types.Scope().Lookup(typeName); object != nil {
			return object.Type()
		}
	}
	if b.loaded.Types.Name() == packageName {
		if object := b.loaded.Types.Scope().Lookup(typeName); object != nil {
			return object.Type()
		}
	}
	return nil
}

// fieldTypeRef 返回字段的类型引用，并在需要时套用覆盖声明。
//
// 覆盖只在字段本身不可映射时生效：可映射的字段必须走正常解析，否则覆盖会变成"任意改写
// 契约"的后门。字段可映射时若有对应覆盖，同样报错，避免声明与实际脱节。
func (b *builder) fieldTypeRef(owner string, variable *types.Var) (apikit.TypeRef, error) {
	ref, err := b.typeRef(variable.Type())
	key := owner + "." + variable.Name()
	override, hasOverride := b.overrides[key]
	if !hasOverride {
		return ref, err
	}
	if err == nil {
		return apikit.TypeRef{}, fmt.Errorf(
			"字段 %s 可以正常映射（%s），不应声明类型覆盖",
			key,
			ref.Kind,
		)
	}
	b.usedOverrides[key] = struct{}{}
	return override, nil
}

// unusedOverrideProblems 报告没有被任何字段命中的覆盖声明。
//
// 覆盖指向一个不存在的字段通常是改名后忘记同步：静默忽略会让字段重新变成不可映射，而
// 错误又被"声明存在"掩盖，因此这里直接失败。
func (b *builder) unusedOverrideProblems() []diagnostic {
	problems := make([]diagnostic, 0)
	for key := range b.overrides {
		if _, ok := b.usedOverrides[key]; ok {
			continue
		}
		problems = append(problems, diagnostic{
			file:   handlerPackage,
			line:   1,
			rule:   "类型覆盖未命中",
			detail: key + " 没有命中任何字段，检查字段名是否已改名",
		})
	}
	return problems
}

// splitQualifiedName 拆分 包名.类型名 形式的引用。
func splitQualifiedName(target string) (string, string, bool) {
	for index := len(target) - 1; index > 0; index-- {
		if target[index] != '.' {
			continue
		}
		packageName := target[:index]
		typeName := target[index+1:]
		if packageName == "" || typeName == "" {
			return "", "", false
		}
		return packageName, typeName, true
	}
	return "", "", false
}

package apigen

import (
	"go/constant"
	"go/types"
	"sort"

	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// errorCodePrefix 是错误代码常量的命名前缀。
//
// 识别条件是"导出 + 该前缀 + 字符串常量"：错误码只在 apikit 声明一次，生成器按命名约定
// 读出，不在生成器里另建一份清单。
const errorCodePrefix = "Code"

// extractErrorCodes 从 apikit 包作用域提取全部错误代码常量。
//
// 错误表只覆盖"哪些错误映射到哪个码"，兜底 404 / 405 与 OutcomeError 的结论码都不经过表，
// 因此错误码全集只能从常量声明读出。一条都取不到时返回问题而不是空集合：空集合会让前端
// 以为服务端没有错误码，比生成失败更糟。
func (b *builder) extractErrorCodes() ([]apikit.ErrorCode, []diagnostic) {
	pkg := b.markerTypes()
	if pkg == nil {
		return nil, []diagnostic{{
			file:   markerPackage,
			line:   1,
			rule:   "错误代码包缺失",
			detail: "加载结果里没有 " + markerPackage + "，无法提取错误代码",
		}}
	}
	codes := make([]apikit.ErrorCode, 0)
	problems := make([]diagnostic, 0)
	seen := make(map[string]string)
	scope := pkg.Scope()
	for _, name := range scope.Names() {
		object := scope.Lookup(name)
		if !isErrorCodeConstant(object) {
			continue
		}
		value, ok := constantString(object)
		if !ok {
			problems = append(problems, diagnostic{
				file:   markerPackage,
				line:   1,
				rule:   "错误代码声明无效",
				detail: name + " 必须是字符串常量，取值才能作为稳定错误代码",
			})
			continue
		}
		if previous, ok := seen[value]; ok {
			problems = append(problems, diagnostic{
				file:   markerPackage,
				line:   1,
				rule:   "错误代码取值重复",
				detail: previous + " 与 " + name + " 都是 " + value + "，取值必须唯一",
			})
			continue
		}
		seen[value] = name
		codes = append(codes, apikit.ErrorCode{Name: name, Value: value})
	}
	if len(codes) == 0 {
		problems = append(problems, diagnostic{
			file:   markerPackage,
			line:   1,
			rule:   "错误代码集合为空",
			detail: "apikit 里没有导出以 " + errorCodePrefix + " 开头的字符串常量",
		})
	}
	sort.Slice(codes, func(left, right int) bool {
		if codes[left].Value != codes[right].Value {
			return codes[left].Value < codes[right].Value
		}
		return codes[left].Name < codes[right].Name
	})
	problems = append(problems, checkErrorCodeProperties(codes)...)
	return codes, problems
}

// checkErrorCodeProperties 校验错误代码在 TypeScript 侧的属性名唯一。
//
// 属性名由常量名去掉 Code 前缀后转小驼峰得到：CodeFooBar 与 CodeFoobar 都会得到 fooBar，
// 对象字面量里后写覆盖前写，声明的常量会静默丢失一个。折叠是生成期就能判定的静态事实，
// 因此在这里直接让生成失败，而不是留到前端才发现少了一个错误码。
func checkErrorCodeProperties(codes []apikit.ErrorCode) []diagnostic {
	problems := make([]diagnostic, 0)
	owner := make(map[string]string, len(codes))
	for _, code := range codes {
		property := errorCodeProperty(code.Name)
		if previous, ok := owner[property]; ok {
			problems = append(problems, diagnostic{
				file:   markerPackage,
				line:   1,
				rule:   "错误代码属性名重复",
				detail: previous + " 与 " + code.Name + " 都映射为 TypeScript 属性 " + property + "，生成结果会覆盖其中一个",
			})
			continue
		}
		owner[property] = code.Name
	}
	return problems
}

// markerTypes 返回 apikit 包的类型信息。
func (b *builder) markerTypes() *types.Package {
	if b.loaded.Types == nil {
		return nil
	}
	if b.loaded.Types.Path() == markerPackage {
		return b.loaded.Types
	}
	for _, imported := range b.loaded.Imports {
		if imported.Types != nil && imported.Types.Path() == markerPackage {
			return imported.Types
		}
	}
	return nil
}

// isErrorCodeConstant 判断一个作用域对象是否是可识别的错误代码常量。
func isErrorCodeConstant(object types.Object) bool {
	if object == nil || !object.Exported() {
		return false
	}
	if len(object.Name()) <= len(errorCodePrefix) || object.Name()[:len(errorCodePrefix)] != errorCodePrefix {
		return false
	}
	constantObject, ok := object.(*types.Const)
	if !ok {
		return false
	}
	return constantObject.Val().Kind() == constant.String
}

// constantString 返回常量声明里的字符串取值。
func constantString(object types.Object) (string, bool) {
	constantObject, ok := object.(*types.Const)
	if !ok || constantObject.Val().Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(constantObject.Val()), true
}

package apigen

import (
	"fmt"
	"go/ast"
	"go/types"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/packages"
)

// handlerMethod 是一个带 @api 声明的 Handler 方法。
type handlerMethod struct {
	// file 是仓库相对路径。
	file string
	// directive 是解析后的路由声明。
	directive directive
	// receiver 是接收者类型名。
	receiver string
	// name 是方法名。
	name string
	// signature 是方法签名。
	signature *types.Signature
}

// Scan 收集带 @api 声明的方法。
//
// 一条都没有扫到视为失败：注释写错或包路径变更都应当立刻暴露，而不是生成一份空路由表。
func Scan(root string, loaded *packages.Package) ([]handlerMethod, []diagnostic) {
	methods := make([]handlerMethod, 0, 8)
	problems := make([]diagnostic, 0)
	fset := loaded.Fset
	for _, file := range loaded.Syntax {
		position := fset.Position(file.Pos())
		relative := relativePath(root, position.Filename)
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Doc == nil || function.Recv == nil {
				continue
			}
			if !strings.Contains(function.Doc.Text(), directivePrefix) {
				continue
			}
			scanned, scanProblems := scanMethod(loaded, relative, function)
			problems = append(problems, scanProblems...)
			if len(scanProblems) == 0 {
				methods = append(methods, scanned)
			}
		}
	}
	if len(methods) == 0 && len(problems) == 0 {
		problems = append(problems, diagnostic{
			file:   handlerPackage,
			line:   1,
			rule:   "扫描结果为空",
			detail: "没有找到任何 @api 声明，检查扫描包路径与注释写法",
		})
	}
	return methods, problems
}

// scanMethod 扫描单个方法声明。
func scanMethod(
	loaded *packages.Package,
	file string,
	function *ast.FuncDecl,
) (handlerMethod, []diagnostic) {
	directives, problems := parseDirectives(loaded.Types, function.Doc, file, loaded.Fset)
	switch len(directives) {
	case 0:
		return handlerMethod{}, problems
	case 1:
		// 继续校验签名。
	default:
		problems = append(problems, diagnostic{
			file:   file,
			line:   loaded.Fset.Position(function.Pos()).Line,
			rule:   "重复的 @api 声明",
			detail: fmt.Sprintf("方法 %s 有 %d 条 @api 声明，一条路由对应一个方法", function.Name.Name, len(directives)),
		})
		return handlerMethod{}, problems
	}
	object, ok := loaded.TypesInfo.Defs[function.Name].(*types.Func)
	if !ok {
		problems = append(problems, diagnostic{
			file:   file,
			line:   loaded.Fset.Position(function.Pos()).Line,
			rule:   "无法解析方法签名",
			detail: function.Name.Name,
		})
		return handlerMethod{}, problems
	}
	signature, ok := object.Type().(*types.Signature)
	if !ok {
		return handlerMethod{}, problems
	}
	receiver := receiverNamed(signature.Recv())
	if receiver == nil {
		problems = append(problems, diagnostic{
			file:   file,
			line:   loaded.Fset.Position(function.Pos()).Line,
			rule:   "Handler 接收者",
			detail: "接收者必须是具名类型",
		})
		return handlerMethod{}, problems
	}
	if !receiver.Obj().Exported() {
		problems = append(problems, diagnostic{
			file:   file,
			line:   loaded.Fset.Position(function.Pos()).Line,
			rule:   "Handler 接收者未导出",
			detail: fmt.Sprintf("%s 必须导出：生成的路由注册代码在另一个包内引用它", receiver.Obj().Name()),
		})
		return handlerMethod{}, problems
	}
	if !function.Name.IsExported() {
		problems = append(problems, diagnostic{
			file:   file,
			line:   loaded.Fset.Position(function.Pos()).Line,
			rule:   "Handler 方法未导出",
			detail: function.Name.Name,
		})
		return handlerMethod{}, problems
	}
	return handlerMethod{
		file:      file,
		directive: directives[0],
		receiver:  receiver.Obj().Name(),
		name:      function.Name.Name,
		signature: signature,
	}, problems
}

// receiverNamed 返回方法接收者指向的具名类型。
func receiverNamed(recv *types.Var) *types.Named {
	if recv == nil {
		return nil
	}
	target := recv.Type()
	if pointer, ok := target.(*types.Pointer); ok {
		target = pointer.Elem()
	}
	named, ok := target.(*types.Named)
	if !ok {
		return nil
	}
	return named
}

// relativePath 把绝对路径转换为仓库相对路径。
//
// 生成产物里不出现绝对路径：同一份源码在不同机器上生成的结果必须字节一致。
func relativePath(root string, absolute string) string {
	relative, err := filepath.Rel(root, absolute)
	if err != nil {
		return filepath.ToSlash(absolute)
	}
	return filepath.ToSlash(relative)
}

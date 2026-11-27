// Package apigen 从 Go 源码生成类型化 API 的路由注册代码。
//
// 处理流程：加载 → 扫描 @api 注释 → 校验签名与路径 → 构建 IR → 渲染 Go 路由注册代码。
// 生成器只读源码，不执行任何 Handler，也不在运行期缓存类型信息：同一份源码连续两次
// 生成必须得到字节一致的产物。
package apigen

import (
	"fmt"
	"strings"

	"golang.org/x/tools/go/packages"
)

// 生成器涉及的固定路径。
const (
	// handlerPackage 是被扫描的 Handler 包。
	handlerPackage = "github.com/lingting/agentflow/internal/httpapi"
	// markerPackage 是标记类型与 IR 所在包。
	markerPackage = "github.com/lingting/agentflow/packages/sdk-go/apikit"
	// defaultOutputDirectory 是生成产物的默认目录。
	defaultOutputDirectory = "packages/sdk-go/apiroutes"
	// generatedFileName 是生成文件名。
	generatedFileName = "routes.gen.go"
)

// loadMode 是类型加载模式：需要语法树、类型信息与全部依赖，才能读出跨包类型。
const loadMode = packages.NeedName |
	packages.NeedFiles |
	packages.NeedCompiledGoFiles |
	packages.NeedImports |
	packages.NeedTypes |
	packages.NeedTypesInfo |
	packages.NeedSyntax |
	packages.NeedDeps

// Load 加载生成所需的 Handler 包及其依赖。
//
// 加载失败（包括被扫描包自身有编译错误）一律返回错误：类型读不全时不得继续生成，
// 也不得退化为按字符串猜类型。
func Load(root string) (*packages.Package, error) {
	loaded, err := loadPackages(root, handlerPackage)
	if err != nil {
		return nil, err
	}
	if len(loaded) != 1 {
		return nil, fmt.Errorf("加载 %s 期望 1 个包，实际 %d 个", handlerPackage, len(loaded))
	}
	return loaded[0], nil
}

// loadPackages 按固定模式加载指定包。
func loadPackages(root string, pattern string) ([]*packages.Package, error) {
	config := &packages.Config{
		Dir:  root,
		Mode: loadMode,
	}
	loaded, err := packages.Load(config, pattern)
	if err != nil {
		return nil, fmt.Errorf("加载包 %s 失败: %w", pattern, err)
	}
	if len(loaded) == 0 {
		return nil, fmt.Errorf("加载包 %s 没有结果", pattern)
	}
	if problems := packageProblems(loaded); len(problems) > 0 {
		return nil, fmt.Errorf("加载包 %s 失败: %s", pattern, strings.Join(problems, "; "))
	}
	return loaded, nil
}

// packageProblems 收集加载过程中出现的诊断信息。
func packageProblems(loaded []*packages.Package) []string {
	problems := make([]string, 0, len(loaded))
	for _, pkg := range loaded {
		for _, problem := range pkg.Errors {
			problems = append(problems, problem.Error())
		}
	}
	return problems
}

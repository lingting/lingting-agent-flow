// Package apigen 是 internal/apigen 的 unit 用例包：核对生成器的扫描、校验、IR 与产物。
//
// 落点来自 s0/p1.md §12：DSL 扫描完整性、签名与占位符匹配、类型映射、注册结果一致性与
// 生成确定性都必须有可观察的检查，而不是只靠"生成器没报错"。
//
// 用例只读仓库源码并调用 internal/apigen 的导出函数（Build / Inspect / Run），不启动服务、
// 不访问数据库、不写仓库文件：确定性用例把产物写进 testkit.Dir 下的用例独占目录。
// 因此不声明 Resources，也不声明 DedicatedWorker。
package apigen

import (
	"path/filepath"
	"runtime"
	"sync"

	"github.com/lingting/agentflow/internal/testrunner"
)

const (
	// caseGroup 是本包用例的分组名，也是本包验收的执行集合名。
	caseGroup = "unit-apigen"
	// packagePath 是本包用例的来源 go test 包，也是串行作用域的判定输入。
	packagePath = "tests/unit/apigen"
)

// 仓库根目录在单个测试进程内只解析一次：用例都读同一份源码。
var (
	rootOnce  sync.Once
	repoRoot  string
	rootError error
)

// register 登记一条可并行用例。
func register(name string, run func(*testrunner.Context)) testrunner.Case {
	return testrunner.Register(testrunner.Case{
		ID:       caseGroup + "/" + name,
		Package:  packagePath,
		Parallel: true,
		Run:      run,
	})
}

// repositoryRoot 返回仓库根目录的绝对路径。
//
// 它通过本文件的编译期源码路径定位，与当前工作目录无关：执行器的工作目录可能是任意目录，
// 而生成器必须读仓库里的真实源码。
func repositoryRoot(t *testrunner.Context) string {
	t.Helper()
	rootOnce.Do(func() {
		_, currentFile, _, ok := runtime.Caller(0)
		if !ok {
			rootError = errLocateSource
			return
		}
		// tests/unit/apigen/case.go → 仓库根目录。
		repoRoot = filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(currentFile))))
	})
	if rootError != nil {
		t.Fatalf("定位仓库根目录失败: %v", rootError)
	}
	return repoRoot
}

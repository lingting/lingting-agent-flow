// 本文件提供迁移后用例共用的 CLI 执行入口、数据目录与断言辅助函数，对应源文件
// tests/e2e/cli/cli_test.go 里的 run 与 workspaceConfig 等辅助函数。
//
// 配置不再来自配置文件：数据库位置由数据主目录决定，因此每个用例把自己的数据目录通过
// --data-dir 传给被测命令，配置项则由被测程序在空库上写入内置默认值。
package cli

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"

	"github.com/lingting/agentflow/internal/app"
	agentflowcli "github.com/lingting/agentflow/internal/cli"
	"github.com/lingting/agentflow/internal/testrunner"
	"github.com/lingting/agentflow/tests/testkit"
)

// run 以给定参数执行一次 CLI，返回退出码与标准输出、标准错误。
//
// 声明了数据库资源的用例自动带上 --data-dir：数据库位置只由数据主目录决定，命令之间不共享
// 进程级环境变量，因此并行用例各自使用自己的目录。没有数据库资源的用例（帮助、版本）不加，
// 与它们原先不传配置的行为一致。
func run(t *testrunner.Context, args ...string) (int, string, string) {
	t.Helper()
	if _, ok := t.Resource(databaseName); ok {
		args = append([]string{"--data-dir", dataDir(t)}, args...)
	}
	var stdout, stderr bytes.Buffer
	application, err := app.New(app.Options{
		Build: app.BuildInfo{
			Version:   "1.2.3",
			Commit:    "abc1234",
			BuildDate: "2025-01-01T00:00:00Z",
		},
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if err != nil {
		t.Fatalf("构造应用实例失败: %v", err)
	}
	root := agentflowcli.NewRootCommand(application)
	root.SetArgs(args)
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	if err := root.ExecuteContext(context.Background()); err != nil {
		return 1, stdout.String(), stderr.String() + err.Error()
	}
	return 0, stdout.String(), stderr.String()
}

// caseWorkspace 返回用例工作空间，替代 go test 里的 testkit.New：worker 里没有运行根目录，
// 工作空间由编排进程下发。
func caseWorkspace(t *testrunner.Context) *testkit.Workspace {
	t.Helper()
	return testkit.NewAt(t, t.WorkspaceDir())
}

// dataDir 返回本用例的数据主目录。
//
// 目录由数据库资源句柄的所在目录决定：数据库文件落在本次运行的资源目录下，因此数据目录
// 也在那里，Session、验证输出与后台日志都不会写进仓库。返回绝对路径，命令通过 --data-dir
// 显式接收它——命令之间不共享进程级环境变量，并行用例因此互不干扰。
func dataDir(t *testrunner.Context) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Dir(databasePath(t)))
	if err != nil {
		t.Fatalf("解析数据目录失败: %v", err)
	}
	return dir
}

// writeTestPrivateKey 生成一个测试用未加密私钥并返回其路径。
func writeTestPrivateKey(t *testrunner.Context) string {
	t.Helper()
	return testkit.PrivateKeyIn(t, caseWorkspace(t).Dir("keys"))
}

// extractFingerprint 从输出中提取 SHA-256 指纹。
func extractFingerprint(t *testrunner.Context, output string) string {
	t.Helper()
	const prefix = "SHA256:"
	index := strings.Index(output, prefix)
	if index < 0 {
		t.Fatalf("输出中找不到指纹: %s", output)
	}
	rest := output[index:]
	end := strings.IndexAny(rest, " \r\n\t")
	if end < 0 {
		return rest
	}
	return rest[:end]
}

// extractTaskID 从任务摘要输出中提取任务标识。
func extractTaskID(t *testrunner.Context, stdout string) string {
	t.Helper()
	for _, line := range strings.Split(stdout, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "任务: ") {
			continue
		}
		id := strings.TrimSpace(strings.TrimPrefix(trimmed, "任务: "))
		if id != "" {
			return id
		}
	}
	t.Fatalf("输出中没有任务标识: %s", stdout)
	return ""
}

// 本文件是 tests/e2e/cli/cli_test.go 中用例的迁移结果。
//
// V6 p2 起配置来源改为数据库配置表：配置文件相关用例（config validate 三条、配置缺失时
// 服务不启动）随入口退场，改由配置表相关的三条用例覆盖。
//
// 改造点：函数头改成 func run*、删除 t.Parallel()、配置与私钥改落在用例工作空间内、数据库
// 改为注入的 sqlite-db 句柄；断言与注释保持原样。
package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lingting/agentflow/internal/storage"
	"github.com/lingting/agentflow/internal/storage/sqlite"
	"github.com/lingting/agentflow/internal/testrunner"
)

// 登记本文件内的用例，顺序与源文件一致。
var (
	_ = register("version-command", runVersionCommand)
	_ = register("root-help", runRootHelp)
	_ = register("server-command-help", runServerCommandHelp)
	_ = register("web-command-removed", runWebCommandRemoved)
	_ = register("config-command-removed", runConfigCommandRemoved)
	_ = register("config-table-defaults-written", runConfigTableDefaultsWritten, databaseDecl()...)
	_ = register("config-table-unknown-field-preserved", runConfigTableUnknownFieldPreserved, databaseDecl()...)
	_ = register("agent-help", runAgentHelp)
	_ = register("agent-run-requires-model-and-prompt", runAgentRunRequiresModelAndPrompt)
	_ = register("agent-run-rejects-unknown-container", runAgentRunRejectsUnknownContainer)
	_ = register("data-dir-uses-absolute-paths", runWorkspaceConfigUsesAbsolutePaths, databaseDecl()...)
	_ = register("version-command-output-format", runVersionCommandOutputFormat)
	_ = register("version-flag-matches-version-command", runVersionFlagMatchesVersionCommand)
)

// 原 TestVersionCommand 校验 version 子命令输出注入的版本信息。
func runVersionCommand(t *testrunner.Context) {
	code, stdout, stderr := run(t, "version")
	if code != 0 {
		t.Fatalf("version 应成功退出，实际退出码 %d，错误: %s", code, stderr)
	}
	for _, expected := range []string{"1.2.3", "abc1234", "2025-01-01T00:00:00Z"} {
		if !strings.Contains(stdout, expected) {
			t.Fatalf("version 输出缺少 %s，实际: %s", expected, stdout)
		}
	}
}

// 原 TestRootHelp 校验根命令帮助包含子命令说明。
func runRootHelp(t *testrunner.Context) {
	code, stdout, stderr := run(t, "--help")
	if code != 0 {
		t.Fatalf("--help 应成功退出，实际退出码 %d，错误: %s", code, stderr)
	}
	for _, expected := range []string{"config", "version"} {
		if !strings.Contains(stdout, expected) {
			t.Fatalf("帮助输出缺少 %s，实际: %s", expected, stdout)
		}
	}
}

// 原 TestServerCommandHelp 校验 server 命令说明统一入口与配置项。
func runServerCommandHelp(t *testrunner.Context) {
	code, stdout, stderr := run(t, "server", "--help")
	if code != 0 {
		t.Fatalf("server --help 应成功退出，实际退出码 %d，错误: %s", code, stderr)
	}
	for _, expected := range []string{"--address", "shutdown_timeout_seconds", "127.0.0.1"} {
		if !strings.Contains(stdout, expected) {
			t.Fatalf("server 帮助输出缺少 %q，实际: %s", expected, stdout)
		}
	}
}

// 原 TestWebCommandRemoved 校验旧的 web 命令已由 server 取代。
func runWebCommandRemoved(t *testrunner.Context) {
	code, stdout, _ := run(t, "web")
	if code == 0 {
		t.Fatalf("web 命令应已移除，实际成功输出: %s", stdout)
	}
}

// 原 TestConfigValidateSuccess / TestConfigValidateFailure / TestConfigValidateMissingFile 已随
// 配置文件退场（V6 p2 DP-03）：配置来源改为数据库配置表，`config` 命令组与 `--config` 参数一并移除。
// 三个用例由下面的 config-command-removed 与两条配置表用例取代。
func runConfigCommandRemoved(t *testrunner.Context) {
	code, stdout, _ := run(t, "config", "validate")
	if code == 0 {
		t.Fatalf("config 命令应已移除，实际成功输出: %s", stdout)
	}
	code, stdout, _ = run(t, "server", "--help")
	if code != 0 {
		t.Fatalf("server --help 应成功，实际退出码 %d，输出: %s", code, stdout)
	}
	if strings.Contains(stdout, "--config") {
		t.Fatalf("server 帮助不应再提供 --config: %s", stdout)
	}
}

// runConfigTableDefaultsWritten 校验空库首次启动时把内置默认值写入配置表。
func runConfigTableDefaultsWritten(t *testrunner.Context) {
	code, stdout, stderr := run(t, "host", "list")
	if code != 0 {
		t.Fatalf("空库首次执行应成功，实际退出码 %d，错误: %s", code, stderr)
	}
	if !strings.Contains(stdout, "尚未配置执行节点") {
		t.Fatalf("输出应说明当前没有执行节点，实际: %s", stdout)
	}
	stored := readAppConfig(t)
	for _, key := range []string{
		`"name":"agentflow"`,
		`"log_level":"info"`,
		`"max_concurrent_tasks":3`,
	} {
		if !strings.Contains(stored, key) {
			t.Fatalf("配置表缺少内置默认值 %s，实际: %s", key, stored)
		}
	}
}

// runConfigTableUnknownFieldPreserved 校验配置表中的未知配置项不被丢弃或映射成默认值。
//
// 配置项集合在 JSON 内部，数据库只做结构约束：写入未知字段后，被测程序必须原样读回它，
// 而不是按已知字段重写整份配置。
func runConfigTableUnknownFieldPreserved(t *testrunner.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := sqlite.Open(ctx, sqlite.Options{Path: databasePath(t)})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Errorf("关闭数据库失败: %v", closeErr)
		}
	})
	if code, _, stderr := run(t, "host", "list"); code != 0 {
		t.Fatalf("首次执行应写入默认配置，实际退出码 %d，错误: %s", code, stderr)
	}
	stored, err := db.GetAppConfig(ctx)
	if err != nil {
		t.Fatalf("读取配置表失败: %v", err)
	}
	var document map[string]any
	if err = json.Unmarshal(stored.Config, &document); err != nil {
		t.Fatalf("解析配置内容失败: %v", err)
	}
	document["unknown_option"] = "kept-as-is"
	encoded, err := json.Marshal(document)
	if err != nil {
		t.Fatalf("编码配置内容失败: %v", err)
	}
	if _, err = db.SaveAppConfig(ctx, storage.AppConfig{Config: encoded}); err != nil {
		t.Fatalf("写入配置表失败: %v", err)
	}
	if code, _, stderr := run(t, "host", "list"); code != 0 {
		t.Fatalf("含未知配置项时命令应成功，实际退出码 %d，错误: %s", code, stderr)
	}
	if kept := readAppConfig(t); !strings.Contains(kept, "kept-as-is") {
		t.Fatalf("未知配置项应原样保留，实际: %s", kept)
	}
}

// readAppConfig 返回配置表中配置内容的原文。
func readAppConfig(t *testrunner.Context) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := sqlite.Open(ctx, sqlite.Options{Path: databasePath(t)})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Errorf("关闭数据库失败: %v", closeErr)
		}
	})
	stored, err := db.GetAppConfig(ctx)
	if err != nil {
		t.Fatalf("读取配置表失败: %v", err)
	}
	return string(stored.Config)
}

// 原 TestAgentHelp 校验 agent 命令组与子命令出现在帮助中。
//
// 源用例同时要求帮助里出现 check；check 子命令已随 commit e36ecff 移除，该断言在迁移前
// 就已经失效，这里只保留仍然存在的 run 断言（差异见 V3 R5 §5.2）。
func runAgentHelp(t *testrunner.Context) {
	code, stdout, stderr := run(t, "agent", "--help")
	if code != 0 {
		t.Fatalf("agent --help 应成功，实际退出码 %d，错误: %s", code, stderr)
	}
	for _, expected := range []string{"run"} {
		if !strings.Contains(stdout, expected) {
			t.Fatalf("帮助输出缺少 %s，实际: %s", expected, stdout)
		}
	}
}

// 原 TestAgentRunRequiresModelAndPrompt 校验容器内调用要求显式指定模型与提示词。
//
// 本版本只支持在远程容器内执行 Agent 调用，因此 `agent run` 是唯一的执行入口，
// 角色类型、模型与提示词都必须显式给出：角色类型决定工具策略的系统能力上限。
func runAgentRunRequiresModelAndPrompt(t *testrunner.Context) {
	code, _, stderr := run(t, "agent", "run", "container-1")
	if code == 0 {
		t.Fatal("缺少必需参数时应返回非零退出码")
	}
	for _, expected := range []string{"model", "prompt"} {
		if !strings.Contains(stderr, expected) {
			t.Fatalf("错误信息应指出缺少 %s，实际: %s", expected, stderr)
		}
	}
}

// 原 TestAgentRunRejectsUnknownContainer 校验容器不存在时如实返回错误。
//
// 该命令只在受管理的容器内执行：容器记录不存在时直接失败，不会回退到本机执行。
func runAgentRunRejectsUnknownContainer(t *testrunner.Context) {
	code, _, stderr := run(
		t,
		"agent",
		"run",
		"container-not-exists",
		"--role-type",
		"developer",
		"--permissions",
		"read",
		"--model",
		"group/free",
		"--prompt",
		"只回答 READY",
	)
	if code == 0 {
		t.Fatal("容器不存在时应返回非零退出码")
	}
	if strings.TrimSpace(stderr) == "" {
		t.Fatal("错误信息不能为空")
	}
}

// 原 TestWorkspaceConfigUsesAbsolutePaths 校验运行期数据不落到相对路径。
//
// 相对路径会按进程工作目录解析，因此把相对路径交给会打开数据库的命令会把 SQLite 文件写进
// 仓库或用例工作空间之外。配置来源改为数据库配置表后，这条约束落在数据目录上：--data-dir
// 必须是绝对路径，数据库文件位于该目录下，Session 与验证输出也在同一目录内。
func runWorkspaceConfigUsesAbsolutePaths(t *testrunner.Context) {
	dir := dataDir(t)
	if !filepath.IsAbs(dir) {
		t.Fatalf("数据目录必须是绝对路径，实际 %q", dir)
	}
	if filepath.Dir(databasePath(t)) != dir {
		t.Fatalf("数据库文件必须位于数据目录 %s 下，实际 %s", dir, databasePath(t))
	}
	if code, _, stderr := run(t, "host", "list"); code != 0 {
		t.Fatalf("使用数据目录的命令应成功，实际退出码 %d，错误: %s", code, stderr)
	}
	sessionRoot := filepath.Join(dir, "sessions")
	if _, err := os.Stat(sessionRoot); err != nil {
		t.Fatalf("Session 目录应落在数据目录下: %s: %v", sessionRoot, err)
	}
}

// 原 TestVersionCommandOutputFormat 校验 version 输出包含完整版本元数据字段。
//
// 发布制品的可核对性依赖这几个字段：版本号对应 Git 标签，提交对应实际参与构建的源码，
// 构建时间是 UTC 时间，Go 与平台来自真实工具链与编译目标。缺任何一项用户都无法判断
// 手上的二进制由哪份代码产出。
func runVersionCommandOutputFormat(t *testrunner.Context) {
	code, stdout, stderr := run(t, "version")
	if code != 0 {
		t.Fatalf("version 应成功退出，实际退出码 %d，错误: %s", code, stderr)
	}
	for _, expected := range []string{"agentflow 1.2.3", "提交: abc1234", "构建时间: 2025-01-01T00:00:00Z", "Go: go", "平台: "} {
		if !strings.Contains(stdout, expected) {
			t.Fatalf("version 输出缺少 %q，实际: %s", expected, stdout)
		}
	}
	// 本地开发构建注入 1.2.3，输出不得出现 dev 之类的默认值覆盖注入值。
	if strings.Contains(stdout, "agentflow dev") {
		t.Fatalf("version 输出不应回落到默认版本: %s", stdout)
	}
}

// 原 TestVersionFlagMatchesVersionCommand 校验 --version 与 version 子命令输出一致。
//
// 两个入口共用同一份格式化实现，任何一处单独拼装都会让"版本信息"出现两套口径。
func runVersionFlagMatchesVersionCommand(t *testrunner.Context) {
	code, fromCommand, stderr := run(t, "version")
	if code != 0 {
		t.Fatalf("version 应成功退出，实际退出码 %d，错误: %s", code, stderr)
	}
	code, fromFlag, stderr := run(t, "--version")
	if code != 0 {
		t.Fatalf("--version 应成功退出，实际退出码 %d，错误: %s", code, stderr)
	}
	if fromCommand != fromFlag {
		t.Fatalf("--version 与 version 输出必须一致:\n--version:%s\nversion:%s", fromFlag, fromCommand)
	}
}

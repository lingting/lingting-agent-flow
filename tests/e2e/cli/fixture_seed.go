// 本文件提供项目与任务用例所需的数据库预置数据，对应源文件
// tests/e2e/cli/project_test.go 与 tests/e2e/cli/task_test.go 里的同名辅助函数。
//
// 数据库一律使用注入的 sqlite-db 句柄路径：预置数据与随后执行的 CLI 命令操作同一份库。
package cli

import (
	"context"
	"time"

	"github.com/lingting/agentflow/internal/domain"
	"github.com/lingting/agentflow/internal/storage/sqlite"
	"github.com/lingting/agentflow/internal/testrunner"
	"github.com/lingting/agentflow/tests/testkit"
)

// seedProjectPrerequisites 在测试数据库中写入执行节点与角色，返回节点标识。
//
// 任务创建会校验节点与角色是否真实存在，因此项目相关的建任务用例都要先落这些记录。
func seedProjectPrerequisites(t *testrunner.Context) string {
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
	now := time.Now().UTC()
	host, err := domain.NewExecutionHost(
		"", "测试节点", "127.0.0.1", 0, "deploy", "", now,
		domain.WithPrivateKey(writeTestPrivateKey(t)),
	)
	if err != nil {
		t.Fatalf("构造执行节点失败: %v", err)
	}
	if err := db.CreateExecutionHost(ctx, host); err != nil {
		t.Fatalf("写入执行节点失败: %v", err)
	}
	for _, seed := range []struct {
		id       string
		roleType domain.RoleType
	}{
		{"planner", domain.RoleTypePlanner},
		{"developer", domain.RoleTypeDeveloper},
	} {
		role, err := domain.NewRole(
			seed.id,
			seed.roleType,
			"provider/model-id",
			"角色提示词",
			domain.DefaultToolsPolicy(seed.roleType),
			now,
		)
		if err != nil {
			t.Fatalf("构造角色失败: %v", err)
		}
		role.ID = domain.ID(seed.id)
		if err := db.CreateRole(ctx, role); err != nil {
			t.Fatalf("写入角色失败: %v", err)
		}
	}
	return host.ID.String()
}

// projectAddArgs 返回一份完整的 project add 参数。
func projectAddArgs(projectID, name string) []string {
	return []string{
		"project", "add",
		"--id", projectID,
		"--name", name,
		"--repo", "ssh://git.example.com/team/repo",
		"--base", "main",
		"--environment", "go",
	}
}

// seedTaskPrerequisites 在配置指定的数据库中写入执行节点与角色。
func seedTaskPrerequisites(t *testrunner.Context) domain.ExecutionHost {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := sqlite.Open(ctx, sqlite.Options{Path: databasePath(t)})
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Errorf("关闭数据库失败: %v", closeErr)
		}
	})
	now := time.Now().UTC()
	host, err := domain.NewExecutionHost(
		"", "测试节点", "127.0.0.1", 0, "deploy", "", now,
		domain.WithPrivateKey(writeTestPrivateKey(t)),
	)
	if err != nil {
		t.Fatalf("构造执行节点失败: %v", err)
	}
	if err := db.CreateExecutionHost(ctx, host); err != nil {
		t.Fatalf("写入执行节点失败: %v", err)
	}
	for _, seed := range []struct {
		id       string
		roleType domain.RoleType
	}{
		{"planner", domain.RoleTypePlanner},
		{"developer", domain.RoleTypeDeveloper},
		{"validator", domain.RoleTypeValidator},
	} {
		role, err := domain.NewRole(
			seed.id,
			seed.roleType,
			"provider/model-id",
			"角色提示词",
			domain.DefaultToolsPolicy(seed.roleType),
			now,
		)
		if err != nil {
			t.Fatalf("构造角色失败: %v", err)
		}
		role.ID = domain.ID(seed.id)
		if err := db.CreateRole(ctx, role); err != nil {
			t.Fatalf("写入角色失败: %v", err)
		}
	}
	// 任务必须关联项目：预先写入一条可被建任务请求引用的项目记录。
	testkit.CreateProject(t, db, testkit.DefaultTestProjectID, now)
	return host
}

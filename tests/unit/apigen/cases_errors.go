package apigen

import (
	"strings"

	"github.com/lingting/agentflow/internal/testrunner"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

func runErrorsPreserveDeclarationOrder(t *testrunner.Context) {
	api := buildAPI(t)
	if len(api.Errors) == 0 {
		t.Fatal("错误映射表为空：全局表必须至少声明一条规则")
	}
	// 顺序即匹配顺序：表不做排序，用例直接校验"越具体的类别越靠前"这一约定。
	for _, rule := range api.Errors {
		if rule.Match != apikit.ErrorMatchIs && rule.Match != apikit.ErrorMatchType {
			t.Fatalf("规则 %s 的匹配方式非法: %q", rule.Name, rule.Match)
		}
		if rule.Name == "" {
			t.Fatal("规则缺少被匹配的错误引用名")
		}
		if rule.Status < 400 || rule.Status > 599 {
			t.Fatalf("规则 %s 的状态码不是错误码: %d", rule.Name, rule.Status)
		}
		if rule.Code == "" {
			t.Fatalf("规则 %s 缺少错误码", rule.Name)
		}
	}
}

func runErrorsPlaceSpecificBeforeBroad(t *testrunner.Context) {
	api := buildAPI(t)
	// 启动与重试流程会把底层错误包进自己的宽泛哨兵，因此更具体的 execution_not_persisted
	// 规则必须排在 app.ErrTaskLaunchFailed / app.ErrTaskRetryFailed 之前。顺序错了，底层
	// 更准确的结论会被吞成 execution_failed（V5 §2.2 的错误表排序约定）。
	specific := indexOfRule(api, "app.ErrTaskWorkspaceNotPersisted")
	broad := []string{"app.ErrTaskLaunchFailed", "app.ErrTaskRetryFailed"}
	if specific < 0 {
		t.Fatal("错误映射表缺少 app.ErrTaskWorkspaceNotPersisted")
	}
	for _, name := range broad {
		index := indexOfRule(api, name)
		if index < 0 {
			t.Fatalf("错误映射表缺少 %s", name)
		}
		if index < specific {
			t.Fatalf("%s（第 %d 条）必须排在 app.ErrTaskWorkspaceNotPersisted（第 %d 条）之后", name, index+1, specific+1)
		}
	}
}

func runErrorsCarryTypeRule(t *testrunner.Context) {
	api := buildAPI(t)
	// 类型规则是"同一类失败共享错误码、底层原因各异"的唯一表达方式：它必须出现在 IR 里，
	// 否则 TS 侧的错误面会漏掉 environment_init_failed。
	found := false
	for _, rule := range api.Errors {
		if rule.Match != apikit.ErrorMatchType {
			continue
		}
		found = true
		if rule.Name != "app.EnvironmentInitError" {
			t.Fatalf("类型规则指向了非预期类型: %s", rule.Name)
		}
		if rule.Code != apikit.CodeEnvironmentInitFailed {
			t.Fatalf("类型规则的错误码应为 %s，实际 %s", apikit.CodeEnvironmentInitFailed, rule.Code)
		}
	}
	if !found {
		t.Fatal("错误映射表缺少类型规则：environment_init_failed 无法表达")
	}
}

func runErrorsCoverDeclaredCodes(t *testrunner.Context) {
	api := buildAPI(t)
	// 每条规则都只能用已声明的错误码常量：IR 里的 Code 必须能在 apikit 的声明集合中找到。
	declared := map[string]struct{}{
		apikit.CodeNotFound:                   {},
		apikit.CodeMethodNotAllowed:           {},
		apikit.CodeInternal:                   {},
		apikit.CodeInvalidRequest:             {},
		apikit.CodeConflict:                   {},
		apikit.CodePreconditionFailed:         {},
		apikit.CodeExecutionFailed:            {},
		apikit.CodeExecutionNotPersisted:      {},
		apikit.CodeEnvironmentUnavailable:     {},
		apikit.CodeEnvironmentBuildInProgress: {},
		apikit.CodeEnvironmentBuildFailed:     {},
		apikit.CodeEnvironmentBuildUncertain:  {},
		apikit.CodeEnvironmentInitFailed:      {},
	}
	for _, rule := range api.Errors {
		if _, ok := declared[rule.Code]; !ok {
			t.Fatalf("规则 %s 使用了未声明的错误码 %q", rule.Name, rule.Code)
		}
	}
}

// indexOfRule 返回规则在表中的位置，找不到时返回 -1。
func indexOfRule(api apikit.API, name string) int {
	for index, rule := range api.Errors {
		if strings.TrimSpace(rule.Name) == name {
			return index
		}
	}
	return -1
}

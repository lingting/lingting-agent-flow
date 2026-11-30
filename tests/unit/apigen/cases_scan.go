package apigen

import (
	"strings"

	"github.com/lingting/agentflow/internal/apigen"
	"github.com/lingting/agentflow/internal/testrunner"
)

// expectedRouteCount 是 V5 的覆盖基线：87 次方法注册（s0/p0.md §2.2）。
const expectedRouteCount = 87

// apiPrefix 是全部接口路径的固定前缀。
const apiPrefix = "/api/v1"

func runScanCoversEveryRoute(t *testrunner.Context) {
	api := buildAPI(t)
	if len(api.Routes) != expectedRouteCount {
		t.Fatalf("IR 路由数应为 %d，实际 %d", expectedRouteCount, len(api.Routes))
	}
	// 每条路由都必须带齐装配信息：缺任何一项，生成的注册代码都无法定位 Handler。
	for _, route := range api.Routes {
		if route.Method == "" || route.Path == "" {
			t.Fatalf("路由缺少方法或路径: %+v", route)
		}
		if route.HandlerType == "" || route.HandlerMethod == "" {
			t.Fatalf("路由 %s 缺少 Handler 信息", route.ID)
		}
		if route.Assembly.HandlersField == "" {
			t.Fatalf("路由 %s 缺少 Handlers 聚合字段", route.ID)
		}
		if route.SourceFile == "" || route.SourceLine <= 0 {
			t.Fatalf("路由 %s 缺少源码位置", route.ID)
		}
		if route.Annotation == "" {
			t.Fatalf("路由 %s 缺少 @api 注释原文", route.ID)
		}
	}
}

func runScanProducesUniqueRoutes(t *testrunner.Context) {
	api := buildAPI(t)
	seen := make(map[string]struct{}, len(api.Routes))
	for _, route := range api.Routes {
		if _, ok := seen[route.ID]; ok {
			t.Fatalf("重复的路由标识: %s", route.ID)
		}
		seen[route.ID] = struct{}{}
	}
	// IR 按 ID 稳定排序：产物字节一致性依赖这一点，用例直接校验顺序。
	for index := 1; index < len(api.Routes); index++ {
		if api.Routes[index-1].ID >= api.Routes[index].ID {
			t.Fatalf("路由未按 ID 排序: %s >= %s", api.Routes[index-1].ID, api.Routes[index].ID)
		}
	}
}

func runScanRecordsPathConstants(t *testrunner.Context) {
	api := buildAPI(t)
	// 路径常量是接口路径的唯一来源：绝大多数 @api 写的是常量而不是字面量，IR 必须记录
	// 它引用的常量名，否则无法回溯"这条路由用的是哪个路径定义"。
	withConstant := 0
	for _, route := range api.Routes {
		if route.PathConstant != "" {
			withConstant++
		}
		// 常量与字面量混用时，IR 的 Path 一律是归一化后的完整路径模板。
		if !strings.HasPrefix(route.Path, apiPrefix) {
			t.Fatalf("路由 %s 的路径没有以 %s 开头", route.ID, apiPrefix)
		}
	}
	if withConstant == 0 {
		t.Fatal("没有任何路由记录路径常量名：@api 应当引用包级路径常量")
	}
}

func runScanRejectsUnknownMethods(t *testrunner.Context) {
	// 真实源码只有合法声明，非法声明的硬失败无法由它触发；这里核对解析层对方法名的
	// 白名单，确保"未支持的方法"不会静默进入 IR。
	api := buildAPI(t)
	allowed := map[string]struct{}{
		"GET": {}, "POST": {}, "PUT": {}, "PATCH": {}, "DELETE": {},
	}
	for _, route := range api.Routes {
		if _, ok := allowed[route.Method]; !ok {
			t.Fatalf("路由 %s 使用了未支持的方法 %s", route.ID, route.Method)
		}
		// HEAD 与 OPTIONS 不允许显式声明：GET 模式由标准库同时匹配 HEAD。
		if route.Method == "HEAD" || route.Method == "OPTIONS" {
			t.Fatalf("路由 %s 显式声明了 %s", route.ID, route.Method)
		}
	}
}

func runInspectReportsFields(t *testrunner.Context) {
	text, err := apigen.Inspect(
		repositoryRoot(t),
		"github.com/lingting/agentflow/internal/httpapi.StartTaskRequest",
	)
	if err != nil {
		t.Fatalf("解析类型失败: %v", err)
	}
	if !strings.Contains(text, "StartTaskRequest") {
		t.Fatalf("解析结果没有包含目标类型:\n%s", text)
	}
	// 字段必须带 JSON 名与可选性：这两项是 SDK 契约的唯一来源。
	for _, expected := range []string{"json=", "options=", "optional="} {
		if !strings.Contains(text, expected) {
			t.Fatalf("解析结果缺少 %q 信息:\n%s", expected, text)
		}
	}
}

func runInspectRejectsUnknownType(t *testrunner.Context) {
	_, err := apigen.Inspect(
		repositoryRoot(t),
		"github.com/lingting/agentflow/internal/httpapi.NotExistType",
	)
	if err == nil {
		t.Fatal("解析不存在的类型必须失败")
	}
	if !strings.Contains(err.Error(), "不存在类型") {
		t.Fatalf("失败原因应当指明类型不存在: %v", err)
	}
}

package apigen

import (
	"strings"

	"github.com/lingting/agentflow/internal/testrunner"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

func runSignatureCarriesPathParams(t *testrunner.Context) {
	api := buildAPI(t)
	// 抽一条多段路径：占位符顺序必须与 Handler 的 Path 参数顺序一致，否则生成代码会把
	// 路径段取错位置。
	route := findRoute(t, api, "GET", "/api/v1/tasks/{taskID}/steps/{stepID}/validations/{runID}/feedback")
	expected := []string{"taskID", "stepID", "runID"}
	actual := make([]string, 0, len(route.Params))
	for _, param := range route.Params {
		if param.Source != apikit.SourcePath {
			continue
		}
		actual = append(actual, param.Placeholder)
		if param.Name != param.Placeholder {
			t.Fatalf("Path 参数名与占位符不一致: 参数 %s，占位符 %s", param.Name, param.Placeholder)
		}
	}
	if strings.Join(actual, ",") != strings.Join(expected, ",") {
		t.Fatalf("Path 参数顺序应为 %v，实际 %v", expected, actual)
	}
}

func runSignatureCarriesQueryFields(t *testrunner.Context) {
	api := buildAPI(t)
	route := findRoute(t, api, "GET", "/api/v1/tasks")
	var query apikit.Param
	found := false
	for _, param := range route.Params {
		if param.Source == apikit.SourceQuery {
			query = param
			found = true
		}
	}
	if !found {
		t.Fatal("任务列表必须声明 Query 参数")
	}
	if len(query.Fields) == 0 {
		t.Fatal("Query 参数必须解析出字段：没有字段说明 query 标签没有被读到")
	}
	// 查询字段按 query 标签命名，且必须记录来源，否则 TS 侧无法区分 json 与 query 契约。
	for _, field := range query.Fields {
		if field.Source != "query" {
			t.Fatalf("Query 字段 %s 的来源应为 query，实际 %q", field.Name, field.Source)
		}
		if field.JSONName == "" {
			t.Fatalf("Query 字段 %s 缺少对外名字", field.Name)
		}
	}
}

func runSignatureDistinguishesOptionalBody(t *testrunner.Context) {
	api := buildAPI(t)
	// 启动与重试允许空请求体：它们必须声明为 OptionalBody，而不是 Body。
	for _, path := range []string{"/api/v1/tasks/{taskID}/start", "/api/v1/tasks/{taskID}/retry"} {
		route := findRoute(t, api, "POST", path)
		body := bodyParam(t, route)
		if body.Source != apikit.SourceOptionalBody {
			t.Fatalf("%s 的请求体应为可选，实际 %q", path, body.Source)
		}
		if !body.Optional {
			t.Fatalf("%s 的可选请求体没有标记 Optional", path)
		}
	}
	// 创建任务必须带请求体：必填语义不能被放宽。
	createRoute := findRoute(t, api, "POST", "/api/v1/tasks")
	createBody := bodyParam(t, createRoute)
	if createBody.Source != apikit.SourceBody {
		t.Fatalf("创建任务的请求体应为必填，实际 %q", createBody.Source)
	}
	if createBody.Optional {
		t.Fatal("必填请求体不得标记 Optional")
	}
}

func runSignatureRejectsBodylessRoutes(t *testrunner.Context) {
	api := buildAPI(t)
	// 无请求体的接口不能凭空多出 body 参数：删除、取消、只读查询都不接受请求体。
	for _, target := range []struct {
		method string
		path   string
	}{
		{"DELETE", "/api/v1/tasks/{taskID}"},
		{"POST", "/api/v1/tasks/{taskID}/cancel"},
		{"GET", "/api/v1/health"},
	} {
		route := findRoute(t, api, target.method, target.path)
		for _, param := range route.Params {
			if param.Source == apikit.SourceBody || param.Source == apikit.SourceOptionalBody {
				t.Fatalf("%s %s 不应声明请求体", target.method, target.path)
			}
		}
	}
}

func runSignatureCarriesNoCookieParams(t *testrunner.Context) {
	api := buildAPI(t)
	// Cookie 解析尚未接入：任何 Cookie 参数都会让生成失败。这里确认现状确实没有使用者。
	for _, route := range api.Routes {
		for _, param := range route.Params {
			if param.Source == apikit.SourceCookie {
				t.Fatalf("路由 %s 声明了 Cookie 参数，但解析运行时尚未接入", route.ID)
			}
		}
	}
}

// bodyParam 返回路由的请求体参数。
func bodyParam(t *testrunner.Context, route apikit.Route) apikit.Param {
	t.Helper()
	for _, param := range route.Params {
		if param.Source == apikit.SourceBody || param.Source == apikit.SourceOptionalBody {
			return param
		}
	}
	t.Fatalf("路由 %s 没有请求体参数", route.ID)
	return apikit.Param{}
}

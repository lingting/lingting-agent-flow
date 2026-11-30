package apigen

import (
	"strings"

	"github.com/lingting/agentflow/internal/apigen"
	"github.com/lingting/agentflow/internal/testrunner"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// buildAPI 构建一次 IR 并断言没有生成期问题。
//
// 每条用例都从同一份真实源码出发：断言"当前源码能被正确扫描与校验"，而不是校验一份
// 脱离源码的模拟数据。
func buildAPI(t *testrunner.Context) apikit.API {
	t.Helper()
	api, warnings, problems, err := apigen.Build(repositoryRoot(t))
	if err != nil {
		t.Fatalf("构建 IR 失败: %v", err)
	}
	if len(problems) > 0 {
		details := make([]string, 0, len(problems))
		for _, problem := range problems {
			details = append(details, problem.String())
		}
		t.Fatalf("生成期存在 %d 处问题:\n%s", len(problems), strings.Join(details, "\n"))
	}
	// 告警不阻断生成，但必须只是已知的 time.Time + omitempty 类别；出现别的告警说明
	// 有新的类型映射问题被静默吞掉了。
	for _, warning := range warnings {
		if !strings.Contains(warning, "encoding/json 不会省略零值") {
			t.Fatalf("出现未登记的生成期告警: %s", warning)
		}
	}
	return api
}

// routeIDs 返回 IR 中全部路由的稳定标识集合。
func routeIDs(api apikit.API) map[string]apikit.Route {
	index := make(map[string]apikit.Route, len(api.Routes))
	for _, route := range api.Routes {
		index[route.ID] = route
	}
	return index
}

// findRoute 返回指定 Method + Path 的路由。
func findRoute(t *testrunner.Context, api apikit.API, method, path string) apikit.Route {
	t.Helper()
	id := method + " " + path
	route, ok := routeIDs(api)[id]
	if !ok {
		t.Fatalf("IR 中缺少路由 %s", id)
	}
	return route
}

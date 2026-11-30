package apigen

import (
	"github.com/lingting/agentflow/internal/testrunner"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

func runResponseStatusesMatchMarkers(t *testrunner.Context) {
	api := buildAPI(t)
	// 七种成功语义都必须有真实使用者，否则"标记类型覆盖完整"只是纸面结论。
	cases := []struct {
		method string
		path   string
		status apikit.ResponseStatus
	}{
		{"GET", "/api/v1/roles", apikit.StatusOK},
		{"GET", "/api/v1/health", apikit.StatusProbe},
		{"GET", "/api/v1/environments/{environmentType}/{environmentName}/versions/{versionNumber}/build-status", apikit.StatusDual},
		{"POST", "/api/v1/projects", apikit.StatusCreated},
		{"POST", "/api/v1/tasks/{taskID}/start", apikit.StatusAccepted},
		{"DELETE", "/api/v1/tasks/{taskID}", apikit.StatusNoContent},
	}
	for _, item := range cases {
		route := findRoute(t, api, item.method, item.path)
		if route.RouteResponse.Status != item.status {
			t.Fatalf("%s %s 的状态语义应为 %q，实际 %q", item.method, item.path, item.status, route.RouteResponse.Status)
		}
	}
}

func runResponseStreamIsTyped(t *testrunner.Context) {
	api := buildAPI(t)
	route := findRoute(t, api, "GET", "/api/v1/tasks/{taskID}/events/stream")
	response := route.RouteResponse
	if !response.Streaming {
		t.Fatal("事件流必须标记为流式响应")
	}
	if response.Status != apikit.StatusOK {
		t.Fatalf("流式响应建立连接时状态固定 200，实际 %q", response.Status)
	}
	// 帧载荷必须是具体类型：留空会让 SDK 退化成 unknown。
	if response.Payload.Kind == "" {
		t.Fatal("流式响应必须声明帧载荷类型")
	}
	// 其余路由不得被误标为流式。
	for _, other := range api.Routes {
		if other.ID == route.ID {
			continue
		}
		if other.RouteResponse.Streaming {
			t.Fatalf("路由 %s 不应标记为流式", other.ID)
		}
	}
}

func runResponsePayloadsAreTyped(t *testrunner.Context) {
	api := buildAPI(t)
	for _, route := range api.Routes {
		if route.RouteResponse.Status == apikit.StatusNoContent {
			// 204 没有响应体：声明载荷会生成一份永远不存在的响应类型。
			if route.RouteResponse.Payload.Kind != "" {
				t.Fatalf("路由 %s 是 204，不应声明响应载荷", route.ID)
			}
			continue
		}
		if route.RouteResponse.Payload.Kind == "" {
			t.Fatalf("路由 %s 缺少响应载荷类型", route.ID)
		}
	}
}

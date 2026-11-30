package apigen

import (
	"strings"

	"github.com/lingting/agentflow/internal/testrunner"
	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

func runTypesAreStableAndComplete(t *testrunner.Context) {
	api := buildAPI(t)
	if len(api.Types) == 0 {
		t.Fatal("类型图为空：接口引用的 DTO 没有被展开")
	}
	// 类型图按包路径 + 类型名稳定排序：TS 产物字节一致性依赖这一点。
	for index := 1; index < len(api.Types); index++ {
		previous := api.Types[index-1]
		current := api.Types[index]
		if previous.Package > current.Package ||
			(previous.Package == current.Package && previous.Name >= current.Name) {
			t.Fatalf("类型图未稳定排序: %s.%s 与 %s.%s", previous.Package, previous.Name, current.Package, current.Name)
		}
	}
	for _, declared := range api.Types {
		if declared.Package == "" || declared.Name == "" {
			t.Fatalf("类型缺少包路径或名字: %+v", declared)
		}
	}
}

func runTypesCarryFieldContracts(t *testrunner.Context) {
	api := buildAPI(t)
	declared, ok := findType(api, "StartTaskRequest")
	if !ok {
		t.Fatal("类型图缺少 StartTaskRequest")
	}
	if len(declared.Fields) == 0 {
		t.Fatal("StartTaskRequest 没有解析出字段")
	}
	for _, field := range declared.Fields {
		if field.Name == "" || field.JSONName == "" {
			t.Fatalf("字段缺少名字: %+v", field)
		}
		if field.GoType == "" {
			t.Fatalf("字段 %s 缺少 Go 类型原文", field.Name)
		}
		// Type 是准确类型引用：TS Builder 不允许解析 GoType 字符串，这是 p1.md §5.3 的硬约束。
		if field.Type.Kind == "" {
			t.Fatalf("字段 %s 缺少类型引用", field.Name)
		}
		if field.Source != "json" {
			t.Fatalf("请求体字段 %s 的来源应为 json，实际 %q", field.Name, field.Source)
		}
	}
}

func runTypesMarkOmittemptyTimeAsRequired(t *testrunner.Context) {
	api := buildAPI(t)
	// time.Time + omitempty 是已知陷阱：encoding/json 不会省略零值结构体，因此这类字段
	// 在 IR 里必须是必填（Optional=false），而不是被当成可省略。
	//
	// 指针形态（*time.Time + omitempty）是合法的可空表达，encoding/json 确实会省略 nil
	// 指针，因此排除在外：它属于 runTypesMarkPointerFieldsNullable 的覆盖范围。
	found := false
	for _, declared := range api.Types {
		for _, field := range declared.Fields {
			if field.Type.Kind != apikit.KindTime {
				continue
			}
			if !strings.Contains(field.Options, "omitempty") {
				continue
			}
			if field.Pointer {
				continue
			}
			found = true
			if field.Optional {
				t.Fatalf(
					"%s.%s 是 time.Time + omitempty，encoding/json 不会省略零值，IR 不得记为可选",
					declared.Name, field.Name,
				)
			}
		}
	}
	if !found {
		t.Fatal("没有找到 time.Time + omitempty 字段：该陷阱的覆盖已失效，需要重新确认现状")
	}
}

func runTypesMarkPointerFieldsNullable(t *testrunner.Context) {
	api := buildAPI(t)
	// 指针 + omitempty 才是真正"可以缺席"的字段：它必须同时标记 Pointer 与 Optional。
	found := false
	for _, declared := range api.Types {
		for _, field := range declared.Fields {
			if !field.Pointer {
				continue
			}
			if !strings.Contains(field.Options, "omitempty") {
				continue
			}
			found = true
			if !field.Optional {
				t.Fatalf("%s.%s 是指针 + omitempty，IR 必须记为可选", declared.Name, field.Name)
			}
		}
	}
	if !found {
		t.Fatal("没有找到指针 + omitempty 字段：可空语义的覆盖已失效")
	}
}

func runTypesExpandDomainEmbedding(t *testrunner.Context) {
	api := buildAPI(t)
	// 覆盖声明把 3 处 json.RawMessage 指向 domain 类型；它们必须真的出现在类型图里，
	// 且内嵌字段被标记出来。
	expected := []string{"RequirementAnalysis", "ImplementationPlan", "PlanningValidationResult"}
	for _, name := range expected {
		if _, ok := findType(api, name); !ok {
			t.Fatalf("类型图缺少覆盖声明指向的 domain 类型 %s", name)
		}
	}
	embedded := 0
	for _, declared := range api.Types {
		for _, field := range declared.Fields {
			if field.Embedded {
				embedded++
			}
		}
	}
	if embedded == 0 {
		t.Fatal("没有任何字段被标记为内嵌 domain 类型")
	}
}

// findType 按类型名查找类型图中的声明。
func findType(api apikit.API, name string) (apikit.Type, bool) {
	for _, declared := range api.Types {
		if declared.Name == name {
			return declared, true
		}
	}
	return apikit.Type{}, false
}

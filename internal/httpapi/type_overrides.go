package httpapi

// APITypeOverrides 是字段类型覆盖的声明入口。
//
// 声明本身不参与运行期：生成器按 go/types 求值读出字面量，据此给无法映射的字段填上真实
// 类型。规划版本的两个快照以 json.RawMessage 原样输出——Go 侧不解释内部结构，但对外确实
// 是 domain 里已经确定的结构，TypeScript SDK 生成器无法从 json.RawMessage 推出这一点。
//
// 字段写法为 类型名.字段名（Go 字段名，不是 JSON 名），类型写法为 包名.类型名。未声明的
// 不可映射字段一律让生成失败，不静默退化为 unknown。
func APITypeOverrides() []TypeOverride {
	return []TypeOverride{
		{
			Field: "PlanningRevisionResponse.RequirementAnalysis",
			Type:  "domain.RequirementAnalysis",
		},
		{
			Field: "PlanningRevisionResponse.ImplementationPlan",
			Type:  "domain.ImplementationPlan",
		},
		{
			Field: "PlanningRevisionResponse.ValidationResult",
			Type:  "domain.PlanningValidationResult",
		},
	}
}

// TypeOverride 是一个字段的类型覆盖声明。
//
// 它与 apikit.TypeOverride 形状一致，但定义在 httpapi：生成器读取的是本包的字面量，
// 运行期不引用 apikit 的同名类型，避免"声明只在生成期存在"这件事被两处定义掩盖。
type TypeOverride struct {
	// Field 是被覆盖的字段，写法为 类型名.字段名。
	Field string
	// Type 是字段的真实类型引用名，写法为 包名.类型名。
	Type string
}

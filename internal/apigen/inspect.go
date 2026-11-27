package apigen

import (
	"fmt"
	"go/types"
	"strings"
)

// Inspect 输出指定类型的解析结果。
//
// 它用于核对类型加载能力（能否读出跨包类型、外部类型与字段标签）：输出包含每个类型的
// 包路径、字段的 Go 类型原文与 JSON 契约，便于判断生成的契约是否符合 encoding/json 的
// 实际行为。目标格式为 <包路径>.<类型名>。
func Inspect(root string, target string) (string, error) {
	packagePath, typeName, err := splitInspectTarget(target)
	if err != nil {
		return "", err
	}
	loaded, err := loadPackages(root, packagePath)
	if err != nil {
		return "", err
	}
	pkg := loaded[0]
	object := pkg.Types.Scope().Lookup(typeName)
	if object == nil {
		return "", fmt.Errorf("包 %s 中不存在类型 %s", packagePath, typeName)
	}
	named, ok := object.Type().(*types.Named)
	if !ok {
		return "", fmt.Errorf("%s 不是具名类型", target)
	}
	builder := newBuilder(root, pkg)
	ref, err := builder.typeRef(named)
	if err != nil {
		return "", err
	}
	output := &strings.Builder{}
	fmt.Fprintf(output, "%s.%s: kind=%s pointer=%t\n", packagePath, typeName, ref.Kind, ref.Pointer)
	for _, collected := range builder.sortedTypes() {
		fmt.Fprintf(output, "%s.%s\n", collected.Package, collected.Name)
		for _, field := range collected.Fields {
			fmt.Fprintf(
				output,
				"  %s %s json=%q options=%q pointer=%t optional=%t embedded=%t\n",
				field.Name,
				field.GoType,
				field.JSONName,
				field.Options,
				field.Pointer,
				field.Optional,
				field.Embedded,
			)
		}
	}
	for _, warning := range builder.sortedWarnings() {
		fmt.Fprintf(output, "告警: %s\n", warning)
	}
	return output.String(), nil
}

// splitInspectTarget 拆分检查目标。
func splitInspectTarget(target string) (string, string, error) {
	index := strings.LastIndex(target, ".")
	if index <= 0 || index == len(target)-1 {
		return "", "", fmt.Errorf("检查目标必须形如 <包路径>.<类型名>，实际是 %q", target)
	}
	return target[:index], target[index+1:], nil
}

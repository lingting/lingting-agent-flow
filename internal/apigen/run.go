package apigen

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Run 执行生成器并返回进程退出码。
//
// 默认模式生成路由注册代码；-inspect 只打印指定类型的解析结果，用于核对类型加载能力。
// 问题列表非空时不写出任何生成物，退出码非 0。
func Run(args []string, stdout io.Writer, stderr io.Writer) int {
	flags := flag.NewFlagSet("agentflow-gen", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "仓库根目录（go.mod 所在目录）")
	output := flags.String("out", "", "生成目录，默认 "+defaultOutputDirectory)
	inspect := flags.String("inspect", "", "只打印指定类型的解析结果，格式 <包路径>.<类型名>")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *inspect != "" {
		text, err := Inspect(*root, *inspect)
		if err != nil {
			fmt.Fprintf(stderr, "错误: %v\n", err)
			return 1
		}
		fmt.Fprint(stdout, text)
		return 0
	}
	api, warnings, problems, err := Build(*root)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return 1
	}
	for _, warning := range warnings {
		fmt.Fprintf(stdout, "告警: %s\n", warning)
	}
	if len(problems) > 0 {
		for _, problem := range problems {
			fmt.Fprintln(stderr, problem.String())
		}
		fmt.Fprintf(stderr, "生成失败: %d 处问题\n", len(problems))
		return 1
	}
	content, err := renderGo(api)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return 1
	}
	directory := *output
	if directory == "" {
		directory = filepath.Join(*root, defaultOutputDirectory)
	}
	if err := writeGenerated(directory, content); err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return 1
	}
	fmt.Fprintf(
		stdout,
		"已生成 %s（%d 条路由，%d 条错误规则）\n",
		filepath.Join(directory, generatedFileName),
		len(api.Routes),
		len(api.Errors),
	)
	return 0
}

// writeGenerated 写出生成文件。
//
// 生成目录可能还不存在（生成物不入库），这里按需创建；文件内容原样写入，不追加时间戳。
func writeGenerated(directory string, content []byte) error {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return fmt.Errorf("创建生成目录失败: %w", err)
	}
	path := filepath.Join(directory, generatedFileName)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return fmt.Errorf("写出生成文件失败: %w", err)
	}
	return nil
}

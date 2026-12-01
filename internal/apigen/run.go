package apigen

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/lingting/agentflow/packages/sdk-go/apikit"
)

// Run 执行生成器并返回进程退出码。
//
// 默认模式生成两份产物：Go 路由注册代码与 TypeScript SDK。-inspect 只打印指定类型的解析
// 结果，用于核对类型加载能力；-check 不写盘，只核对磁盘上的产物与当前源码是否一致。
// 问题列表非空时不写出任何生成物，退出码非 0。
func Run(args []string, stdout io.Writer, stderr io.Writer) int {
	flags := flag.NewFlagSet("agentflow-gen", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "仓库根目录（go.mod 所在目录）")
	output := flags.String("out", "", "Go 生成目录，默认 "+defaultOutputDirectory)
	tsOutput := flags.String("ts-out", "", "TypeScript 生成目录，默认 "+defaultTSOutputDirectory)
	inspect := flags.String("inspect", "", "只打印指定类型的解析结果，格式 <包路径>.<类型名>")
	check := flags.Bool("check", false, "只核对磁盘产物与源码是否一致，不写盘")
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
	// 根目录先解析成绝对路径：生成器内部用 filepath.Rel 把源文件位置转成仓库相对路径，
	// 相对根目录与绝对文件名无法求相对路径，产物里就会漏出绝对路径，破坏生成确定性。
	absoluteRoot, err := filepath.Abs(*root)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return 1
	}
	api, warnings, problems, err := Build(absoluteRoot)
	if err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return 1
	}
	for _, warning := range warnings {
		fmt.Fprintf(stdout, "告警: %s\n", warning)
	}
	artifacts, artifactProblems := renderArtifacts(absoluteRoot, api, *output, *tsOutput)
	problems = append(problems, artifactProblems...)
	if len(problems) > 0 {
		for _, problem := range problems {
			fmt.Fprintln(stderr, problem.String())
		}
		fmt.Fprintf(stderr, "生成失败: %d 处问题\n", len(problems))
		return 1
	}
	if *check {
		return checkArtifacts(artifacts, stdout, stderr)
	}
	if err := writeArtifacts(artifacts); err != nil {
		fmt.Fprintf(stderr, "错误: %v\n", err)
		return 1
	}
	fmt.Fprintf(
		stdout,
		"已生成 %d 个文件（%d 条路由，%d 个类型，%d 条错误规则，%d 个错误代码）\n",
		len(artifacts),
		len(api.Routes),
		len(api.Types),
		len(api.Errors),
		len(api.Codes),
	)
	return 0
}

// artifact 是一个待写出的生成产物。
type artifact struct {
	// path 是相对仓库根目录的路径。
	path string
	// content 是文件内容。
	content []byte
}

// renderArtifacts 渲染全部生成产物（不写盘）。
//
// 两份 Builder 消费同一份 IR：Go 侧只有路由注册代码与清单，TS 侧有类型、方法与清单。
func renderArtifacts(
	root string,
	api apikit.API,
	goOutput string,
	tsOutput string,
) ([]artifact, []diagnostic) {
	goDirectory := goOutput
	if goDirectory == "" {
		goDirectory = defaultOutputDirectory
	}
	tsDirectory := tsOutput
	if tsDirectory == "" {
		tsDirectory = defaultTSOutputDirectory
	}
	goDirectory = resolveDirectory(root, goDirectory)
	tsDirectory = resolveDirectory(root, tsDirectory)
	rendered, err := renderGo(api)
	if err != nil {
		return nil, []diagnostic{{
			file:   handlerPackage,
			line:   1,
			rule:   "Go 产物渲染失败",
			detail: err.Error(),
		}}
	}
	typescript, problems := renderTypeScript(api)
	if len(problems) > 0 {
		return nil, problems
	}
	artifacts := []artifact{
		{path: filepath.Join(goDirectory, generatedFileName), content: rendered},
		{path: filepath.Join(goDirectory, manifestFileName), content: renderGoManifest(api)},
	}
	for name, content := range typescript {
		artifacts = append(artifacts, artifact{path: filepath.Join(tsDirectory, name), content: content})
	}
	sortArtifacts(artifacts)
	return artifacts, nil
}

// resolveDirectory 把生成目录解析成相对仓库根的路径。
//
// 默认目录是相对仓库根的，而 -out / -ts-out 可能给绝对路径：统一在这里处理，产物路径不
// 依赖当前工作目录。
func resolveDirectory(root string, directory string) string {
	if filepath.IsAbs(directory) {
		return directory
	}
	return filepath.Join(root, directory)
}

// sortArtifacts 按路径排序，让写出顺序与日志顺序可重复。
func sortArtifacts(artifacts []artifact) {
	for left := 0; left < len(artifacts); left++ {
		for right := left + 1; right < len(artifacts); right++ {
			if artifacts[right].path < artifacts[left].path {
				artifacts[left], artifacts[right] = artifacts[right], artifacts[left]
			}
		}
	}
}

// renderGoManifest 渲染 Go 侧生成清单。
//
// 与 TS 清单同源：两者都由同一份 IR 推导，内容只差各自产出的文件名。
func renderGoManifest(api apikit.API) []byte {
	buffer := &bytes.Buffer{}
	for _, route := range api.Routes {
		fmt.Fprintf(
			buffer,
			"route %s %s\t%s:%d\n",
			route.Method,
			route.Path,
			route.SourceFile,
			route.SourceLine,
		)
	}
	fmt.Fprintf(buffer, "digest %s\n", digestOf(api))
	return buffer.Bytes()
}

// writeArtifacts 写出全部产物。
//
// 生成目录可能还不存在（产物不入库），这里按需创建；文件内容原样写入，不追加时间戳。
func writeArtifacts(artifacts []artifact) error {
	for _, item := range artifacts {
		directory := filepath.Dir(item.path)
		if err := os.MkdirAll(directory, 0o755); err != nil {
			return fmt.Errorf("创建生成目录失败: %w", err)
		}
		if err := os.WriteFile(item.path, item.content, 0o644); err != nil {
			return fmt.Errorf("写出生成文件失败: %w", err)
		}
	}
	return nil
}

// checkArtifacts 核对磁盘产物与源码是否一致。
//
// 判据只有"重新渲染的结果与磁盘逐字节相同"：产物不入库，因此不存在"源码已改、生成未更新"
// 的静默状态，门禁只需证明当前源码能重新产出当前产物。缺文件与内容不同都算失败。
func checkArtifacts(artifacts []artifact, stdout io.Writer, stderr io.Writer) int {
	stale := make([]string, 0, len(artifacts))
	for _, item := range artifacts {
		current, err := os.ReadFile(item.path)
		if err != nil {
			stale = append(stale, item.path+"（缺失）")
			continue
		}
		if !bytes.Equal(current, item.content) {
			stale = append(stale, item.path+"（内容不一致）")
		}
	}
	if len(stale) > 0 {
		for _, path := range stale {
			fmt.Fprintf(stderr, "生成产物与源码不一致: %s\n", path)
		}
		fmt.Fprintln(stderr, "请执行 make gen 重新生成")
		return 1
	}
	fmt.Fprintf(stdout, "生成产物与源码一致（%d 个文件）\n", len(artifacts))
	return 0
}

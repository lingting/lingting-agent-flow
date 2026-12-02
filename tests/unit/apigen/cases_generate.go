package apigen

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"

	"github.com/lingting/agentflow/internal/apigen"
	"github.com/lingting/agentflow/internal/testrunner"
	"github.com/lingting/agentflow/tests/testkit"
)

func runGenerateIsDeterministic(t *testrunner.Context) {
	// 连续两次生成必须字节一致：产物不入库，确定性是唯一的"漂移门禁"等价方式
	// （V5 的生成物入库裁决：产物不入库，确定性即漂移门禁）。
	first := generateInto(t, "first")
	second := generateInto(t, "second")
	if len(first) == 0 {
		t.Fatal("生成产物为空")
	}
	if len(first) != len(second) {
		t.Fatalf("两次生成的文件数不一致: %d 与 %d", len(first), len(second))
	}
	for name, content := range first {
		other, ok := second[name]
		if !ok {
			t.Fatalf("第二次生成缺少文件 %s", name)
		}
		if !bytes.Equal(content, other) {
			t.Fatalf("文件 %s 两次生成的内容不一致", name)
		}
	}
}

func runGenerateProducesRouteManifest(t *testrunner.Context) {
	artifacts := generateInto(t, "manifest")
	// Go 侧产物固定是 routes.gen.go + gen.manifest，清单必须逐条列出全部路由。
	manifest, ok := artifacts["gen.manifest"]
	if !ok {
		names := make([]string, 0, len(artifacts))
		for name := range artifacts {
			names = append(names, name)
		}
		t.Fatalf("Go 产物缺少 gen.manifest，实际文件: %v", names)
	}
	lines := strings.Split(strings.TrimSpace(string(manifest)), "\n")
	routeLines := 0
	hasDigest := false
	for _, line := range lines {
		if strings.HasPrefix(line, "route ") {
			routeLines++
		}
		if strings.HasPrefix(line, "digest sha256:") {
			hasDigest = true
		}
	}
	if routeLines != expectedRouteCount {
		t.Fatalf("清单里的路由行应为 %d，实际 %d", expectedRouteCount, routeLines)
	}
	if !hasDigest {
		t.Fatal("清单缺少 digest 行：产物哈希是确定性校验的依据")
	}
}

func runGenerateCheckAcceptsCurrentTree(t *testrunner.Context) {
	// -check 不写盘，只核对磁盘产物与源码是否一致。仓库当前状态必须通过：任何不一致都
	// 意味着"源码改过但没重新生成"。
	var stdout, stderr bytes.Buffer
	code := apigen.Run([]string{"-check", "-root", repositoryRoot(t)}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("生成物一致性检查失败（退出码 %d）: %s%s", code, stdout.String(), stderr.String())
	}
}

func runGenerateRejectsUnknownFlag(t *testrunner.Context) {
	// 参数错误必须给出非 0 退出码，而不是静默生成。
	var stdout, stderr bytes.Buffer
	if code := apigen.Run([]string{"-not-a-flag"}, &stdout, &stderr); code == 0 {
		t.Fatal("未知参数必须让生成器以非 0 退出码结束")
	}
}

// generateInto 在用例独占目录里生成一次产物并返回 文件名 → 内容。
func generateInto(t *testrunner.Context, label string) map[string][]byte {
	t.Helper()
	goOutput := filepath.Join(testkit.Dir(t), label, "sdk-go")
	tsOutput := filepath.Join(testkit.Dir(t), label, "sdk-ts")
	var stdout, stderr bytes.Buffer
	code := apigen.Run(
		[]string{"-root", repositoryRoot(t), "-out", goOutput, "-ts-out", tsOutput},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf("生成失败（退出码 %d）: %s%s", code, stdout.String(), stderr.String())
	}
	artifacts := make(map[string][]byte)
	for _, dir := range []string{goOutput, tsOutput} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("读取生成目录 %s 失败: %v", dir, err)
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			content, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil {
				t.Fatalf("读取生成文件 %s 失败: %v", entry.Name(), err)
			}
			artifacts[entry.Name()] = content
		}
	}
	return artifacts
}

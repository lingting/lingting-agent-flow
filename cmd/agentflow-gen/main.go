// Command agentflow-gen 生成类型化 API 的路由注册代码。
//
// 用法：
//
//	agentflow-gen                 生成 packages/sdk-go/apiroutes/routes.gen.go
//	agentflow-gen -inspect 目标   打印指定类型的解析结果（核对类型加载能力）
//
// 生成器只读源码，不执行任何 Handler；产物不入库，构建与检查目标必须先执行生成。
package main

import (
	"os"

	"github.com/lingting/agentflow/internal/apigen"
)

// main 执行生成器并以退出码结束进程。
func main() {
	os.Exit(apigen.Run(os.Args[1:], os.Stdout, os.Stderr))
}

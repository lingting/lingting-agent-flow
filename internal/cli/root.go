// Package cli 实现 AgentFlow 的 Cobra 命令。
//
// 命令层只负责参数解析、结果输出与退出码，业务规则位于 app 与各领域包。
package cli

import (
	"context"
	"fmt"

	"github.com/lingting/agentflow/internal/app"
	"github.com/lingting/agentflow/internal/config"
	"github.com/spf13/cobra"
)

// dataDirFlag 是根命令上的数据目录参数名。
//
// 所有命令都通过它定位数据库：命令组不再接受配置文件路径，配置只存在于数据库的配置表中。
const dataDirFlag = "data-dir"

// dataDir 读取根命令上的 --data-dir 取值，未设置时返回空（由 config.DataDir 决定默认值）。
func dataDir(cmd *cobra.Command) string {
	value, err := cmd.Flags().GetString(dataDirFlag)
	if err != nil {
		return ""
	}
	return value
}

// Execute 构建根命令并在 ctx 下执行，返回进程退出码。
//
// 错误只在此处输出一次，下层不再重复打印。
func Execute(ctx context.Context, a *app.App) int {
	root := NewRootCommand(a)
	if err := root.ExecuteContext(ctx); err != nil {
		fmt.Fprintf(a.Stderr(), "错误: %v\n", err)
		return 1
	}
	return 0
}

// NewRootCommand 构建根命令及其子命令。
func NewRootCommand(a *app.App) *cobra.Command {
	root := &cobra.Command{
		Use:   "agentflow",
		Short: "本地优先的 AI 编码工作流编排器",
		Long: "AgentFlow 把编码需求拆分为可执行步骤，并调度相互隔离的 Pi Agent 会话\n" +
			"完成规划、实现与验证。当前版本仅提供项目骨架与配置校验。",
		Version:       a.Build().Version,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	root.SetVersionTemplate(a.Build().String())
	// 数据目录是所有命令共用的启动定位参数：数据库、Session 与后台日志都落在它下面。
	// 它不是配置项——配置表本身就在数据库里，无法再决定数据库位置。
	root.PersistentFlags().String(
		dataDirFlag,
		"",
		"数据目录（默认 "+config.HomeEnv+" 或 "+config.DefaultHomeDirName+"）",
	)
	root.AddCommand(newVersionCommand(a))
	root.AddCommand(newAgentCommand(a))
	root.AddCommand(newHostCommand(a))
	root.AddCommand(newProjectCommand(a))
	root.AddCommand(newDockerCommand(a))
	root.AddCommand(newExecEnvCommand(a))
	root.AddCommand(newSourceCommand(a))
	root.AddCommand(newCodeCommand(a))
	root.AddCommand(newTaskCommand(a))
	root.AddCommand(newServerCommand(a))
	return root
}

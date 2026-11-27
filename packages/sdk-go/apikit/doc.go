// Package apikit 定义 AgentFlow 类型化 HTTP Handler 的契约与路由运行时。
//
// 包内只有标记类型、响应类型、错误模型、路由运行时与 IR 数据结构，**不得**引用
// internal/*：生成的路由注册代码引用 Handler，而 Handler 只依赖本包，一旦反向引用
// 就会出现导入环。依赖方向固定为：
//
//	cmd/agentflow-gen → internal/apigen → packages/sdk-go/apikit
//	internal/httpapi  → packages/sdk-go/apikit
//	packages/sdk-go/apiroutes → packages/sdk-go/apikit + internal/httpapi
//
// 本包不引入 init() 与包级可变装配状态：运行时所需的日志器、关闭信号与错误映射表
// 由装配方通过 Options 显式传入。
package apikit

// Package httpapi 实现 AgentFlow 的本地 HTTP API。
//
// 本包只做协议转换：请求解析、JSON 编码与状态码映射；业务规则位于 app 与各领域包。
// 所有 API 路径统一挂在 /api/v1 前缀下，前端使用同源相对路径访问。
//
// 错误代码、统一错误响应形状、请求标识与 JSON 写出全部来自 packages/sdk-go/apikit：
// 本包不再保留转发别名或重复定义，错误响应只有一个形状。
package httpapi

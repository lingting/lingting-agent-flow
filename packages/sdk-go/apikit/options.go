package apikit

import "log/slog"

// Options 是路由运行时的装配选项。
//
// 全部字段由装配方显式提供：运行时不读取全局配置，也不在包级保存状态。
type Options struct {
	// Logger 是日志器，为空时使用 slog.Default。
	Logger *slog.Logger
	// Shutdown 在 HTTP 服务开始关闭时被关闭，供流式响应结束推送循环。
	//
	// 为 nil 通道时永远不会就绪，语义等于"没有关闭信号"；流式响应在通道关闭后立即结束
	// 推送循环，不等待连接级超时。请求上下文取消（客户端断开）不需要该信号。
	Shutdown <-chan struct{}
	// Errors 是错误类别 → (状态码, 错误码) 的全局映射表。
	//
	// 全表只有一份，装配方显式传入；为空时一律按内部错误处理（500 + internal_error +
	// 隐藏文案）：没有声明过的错误不得被猜测成 400 或 404。
	Errors *ErrorTable
}

// logger 返回生效的日志器。
func (o Options) logger() *slog.Logger {
	if o.Logger == nil {
		return slog.Default()
	}
	return o.Logger
}

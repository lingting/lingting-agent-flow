/**
 * AgentFlow SDK 的唯一实例。
 *
 * 路径、方法、参数位置与请求 / 响应类型全部来自 `@agentflow/api` 的生成结果：
 * 前端不维护 endpoint 清单，也不自行拼接 `/api/v1/...` 路径。
 *
 * 客户端不带运行期配置，保持同源相对路径：开发环境由 Vite+ 代理转发，生产环境由同一个
 * Go 进程提供页面与接口。
 */
import { createClient, type CallOptions } from "@agentflow/api";

/** 全部业务接口的调用面 */
export const api = createClient();

/**
 * 长耗时接口的调用选项：不设客户端超时。
 *
 * 任务启动、重试、步骤执行、环境构建一类的操作会在服务端真实创建容器、调用 Planner 或
 * 执行远程命令，耗时远超 SDK 的默认 10 秒。沿用默认超时会让客户端提前断开，留下"请求已
 * 取消、服务端仍在推进"的未知状态现场；超时与取消由服务端流程自身管理。
 */
export const LONG_RUNNING_CALL_OPTIONS: CallOptions = { timeoutMs: 0 };

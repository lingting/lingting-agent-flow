/**
 * `@agentflow/api`：AgentFlow HTTP API 的唯一调用入口。
 *
 * 目录构成：
 * - `client.ts` / `stream.ts`：手写运行时（transport、错误模型、SSE 入口），入库；
 * - `types.gen.ts` / `api.gen.ts` / `error_codes.gen.ts`：生成产物，不入库，由 `make gen` 产出。
 *
 * 调用方只从这里导入：页面不拼路径、不定义 Request / Response 类型，也不自己判断
 * 状态码以外的协议细节。
 */
export {
  ApiError,
  DEFAULT_TIMEOUT_MS,
  createTransport,
  type ApiErrorBody,
  type ApiErrorKind,
  type ApiErrorResponse,
  type ApiRequest,
  type ApiResult,
  type CallOptions,
  type ClientOptions,
  type Transport,
  type TransportRequest,
} from "./client";
export { parseEventData, type SseEndpoint } from "./stream";
export { createClient, type AgentFlowApi } from "./api.gen";
export { API_ERROR_CODES, type ApiErrorCode } from "./error_codes.gen";
export * from "./types.gen";

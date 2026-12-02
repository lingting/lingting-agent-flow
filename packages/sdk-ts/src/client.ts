import type { SseEndpoint } from "./stream";

/**
 * AgentFlow API 的请求层。
 *
 * 约定与前端既有实现一致：
 * - 请求一律使用同源相对路径（`/api/v1/...`），不硬编码主机名、端口或开发地址；
 * - 错误按类别区分：HTTP 业务错误、服务不可达、超时、主动取消、响应无法解析；
 * - 只暴露结构化错误信息，不记录请求体或任何凭据。
 *
 * 生成物只负责 method、path 与参数位置，本文件只负责拼地址、发请求与判定结果：调用方
 * 不出现路径字面量，也不需要判断 `response.ok`。
 */

/** 请求默认超时（毫秒） */
export const DEFAULT_TIMEOUT_MS = 10_000;

/** 错误类别：调用方据此选择展示方式与恢复提示 */
export type ApiErrorKind =
  /** 服务返回了非成功状态码 */
  | "http"
  /** 无法建立连接，或连接被中断 */
  | "network"
  /** 超过客户端超时时间 */
  | "timeout"
  /** 调用方主动取消 */
  | "aborted"
  /** 响应内容不是合法的 JSON */
  | "invalid_response";

/** 服务端统一错误结构中的错误描述 */
export type ApiErrorBody = {
  code: string;
  message: string;
  request_id?: string;
};

/** 统一错误结构：`{ "error": { ... } }` */
export type ApiErrorResponse = {
  error: ApiErrorBody;
};

/** 请求层抛出的唯一错误类型，携带足够信息区分失败原因 */
export class ApiError extends Error {
  /** 错误类别 */
  readonly kind: ApiErrorKind;
  /** HTTP 状态码，非 HTTP 错误时为 undefined */
  readonly status?: number;
  /** 服务端返回的错误代码，非统一错误结构时为 undefined */
  readonly code?: string;
  /** 服务端返回的请求标识，便于与日志对应 */
  readonly requestId?: string;
  /** 服务端返回的响应体（已解析），用于展示健康检查等结构化详情 */
  readonly body?: unknown;

  constructor(
    kind: ApiErrorKind,
    message: string,
    options: {
      status?: number;
      code?: string;
      requestId?: string;
      cause?: unknown;
      body?: unknown;
    } = {},
  ) {
    super(message, { cause: options.cause });
    this.name = "ApiError";
    this.kind = kind;
    this.status = options.status;
    this.code = options.code;
    this.requestId = options.requestId;
    this.body = options.body;
  }

  /** 是否为服务不可达类错误（网络失败、超时或取消） */
  get isUnreachable(): boolean {
    return this.kind === "network" || this.kind === "timeout" || this.kind === "aborted";
  }
}

/** 由 SDK 发出的请求描述，便于测试与诊断 */
export type ApiRequest = {
  method: string;
  path: string;
};

/** 一次成功调用的结果 */
export type ApiResult<T> = {
  /** 服务端返回的真实状态码 */
  status: number;
  /** 响应载荷；204 一类的无响应体接口为 undefined */
  data: T;
  /** 实际发出的请求 */
  request: ApiRequest;
};

/** 单次调用选项 */
export type CallOptions = {
  /** 调用方取消信号 */
  signal?: AbortSignal;
  /** 覆盖默认超时（毫秒），传 0 表示不设超时 */
  timeoutMs?: number;
};

/** 客户端构造选项 */
export type ClientOptions = {
  /** 服务基地址，留空表示同源相对路径 */
  baseUrl?: string;
  /** 默认超时（毫秒） */
  timeoutMs?: number;
  /** 自定义 fetch 实现，便于测试注入 */
  fetch?: typeof fetch;
  /** 附加到每个请求的请求头 */
  headers?: Record<string, string>;
};

/** 生成代码传入的请求描述 */
export type TransportRequest = {
  /** 路径参数取值，键是占位符名 */
  path?: Record<string, string | number>;
  /** 请求体，已由生成代码组装成 DTO */
  body?: unknown;
  /** 查询参数，键是服务端字段名 */
  query?: Record<string, unknown>;
  /** 请求头，键是服务端字段名 */
  headers?: Record<string, string>;
};

/** 生成的代码使用的传输层接口 */
export type Transport = {
  /**
   * 发起一次请求并返回结果。
   *
   * accept 列出"载荷相同、状态码不同"的成功状态：探针接口 200 / 503、双状态接口
   * 200 / 202 都属于成功结果，status 如实给出，不当作错误。
   */
  call<T>(
    method: string,
    template: string,
    request?: TransportRequest,
    options?: CallOptions,
    accept?: number[],
  ): Promise<ApiResult<T>>;
  /** 打开一条流式连接 */
  stream(method: string, template: string, request?: TransportRequest): SseEndpoint;
};

/** 按选项构造传输层 */
export function createTransport(options: ClientOptions = {}): Transport {
  const defaultTimeout = options.timeoutMs ?? DEFAULT_TIMEOUT_MS;
  // fetch 在每次请求时解析：调用方（含测试替身）替换全局 fetch 后立即生效，不在构造
  // 传输层时固化成引用。bind 保留 this——浏览器里裸调用 window.fetch 会抛 Illegal invocation。
  const resolveFetch = (): typeof fetch => (options.fetch ?? globalThis.fetch).bind(globalThis);
  const baseUrl = (options.baseUrl ?? "").replace(/\/+$/, "");
  const extraHeaders = options.headers ?? {};

  const buildPath = (template: string, request: TransportRequest | undefined): string => {
    const filled = template.replace(/\{([A-Za-z_][A-Za-z0-9_]*)\}/g, (_match, name: string) => {
      const value = request?.path?.[name];
      if (value === undefined) {
        throw new Error(`路径参数 ${name} 缺失：${template}`);
      }
      return encodeURIComponent(String(value));
    });
    const search = new URLSearchParams();
    for (const [key, value] of Object.entries(request?.query ?? {})) {
      appendQuery(search, key, value);
    }
    const encoded = search.toString();
    return encoded === "" ? filled : `${filled}?${encoded}`;
  };

  return {
    async call<T>(
      method: string,
      template: string,
      request: TransportRequest | undefined,
      callOptions: CallOptions = {},
      accept: number[] = [],
    ): Promise<ApiResult<T>> {
      const path = buildPath(template, request);
      const target = baseUrl === "" ? path : baseUrl + path;
      const timeoutMs = callOptions.timeoutMs ?? defaultTimeout;
      const { response, body } = await send({
        body: request?.body,
        fetchImpl: resolveFetch(),
        headers: { ...extraHeaders, ...request?.headers },
        method,
        path,
        signal: callOptions.signal,
        target,
        timeoutMs,
      });
      const requestId = response.headers.get("X-Request-Id") ?? undefined;
      if (!response.ok && !accept.includes(response.status)) {
        throw httpError(body, response.status, requestId);
      }
      if (response.status === 204 || body === undefined) {
        return { data: undefined as T, request: { method, path }, status: response.status };
      }
      return { data: body as T, request: { method, path }, status: response.status };
    },

    stream(method: string, template: string, request?: TransportRequest): SseEndpoint {
      const path = buildPath(template, request);
      const target = baseUrl === "" ? path : baseUrl + path;
      return {
        url: target,
        open() {
          return new EventSource(target);
        },
      };
    },
  };
}

/** 一次请求的发送参数 */
type SendRequest = {
  body?: unknown;
  fetchImpl: typeof fetch;
  headers: Record<string, string>;
  method: string;
  path: string;
  signal?: AbortSignal;
  target: string;
  timeoutMs: number;
};

/** 发起一次请求并读取响应体 */
async function send(
  request: SendRequest,
): Promise<{ response: Response; body: unknown }> {
  const controller = new AbortController();
  const externalSignal = request.signal;
  if (externalSignal?.aborted) {
    throw new ApiError("aborted", "请求已取消");
  }
  const abortFromCaller = () => controller.abort();
  externalSignal?.addEventListener("abort", abortFromCaller, { once: true });
  let timedOut = false;
  const timer =
    request.timeoutMs > 0
      ? setTimeout(() => {
          timedOut = true;
          controller.abort();
        }, request.timeoutMs)
      : undefined;

  try {
    const headers: Record<string, string> = {
      Accept: "application/json",
      ...request.headers,
    };
    const init: RequestInit = { headers, method: request.method, signal: controller.signal };
    if (request.body !== undefined) {
      headers["Content-Type"] = "application/json";
      init.body = JSON.stringify(request.body);
    }
    let response: Response;
    try {
      response = await request.fetchImpl(request.target, init);
    } catch (error) {
      if (timedOut) {
        throw new ApiError("timeout", `请求超时（${request.timeoutMs} 毫秒）`, { cause: error });
      }
      if (externalSignal?.aborted) {
        throw new ApiError("aborted", "请求已取消", { cause: error });
      }
      throw new ApiError("network", "无法连接 AgentFlow 服务", { cause: error });
    }
    const body = await readJSON(response);
    if (response.ok && body === undefined && response.status !== 204) {
      throw new ApiError("invalid_response", "服务返回的内容不是合法 JSON", {
        requestId: response.headers.get("X-Request-Id") ?? undefined,
        status: response.status,
      });
    }
    return { body, response };
  } finally {
    if (timer !== undefined) {
      clearTimeout(timer);
    }
    externalSignal?.removeEventListener("abort", abortFromCaller);
  }
}

/** 把一次非成功响应转成 ApiError */
function httpError(body: unknown, status: number, fallbackRequestId?: string): ApiError {
  const detail = isApiErrorResponse(body) ? body.error : undefined;
  return new ApiError("http", detail?.message ?? `服务返回错误状态 ${status}`, {
    body,
    code: detail?.code,
    requestId: detail?.request_id ?? fallbackRequestId,
    status,
  });
}

/** 把查询参数写入 URL 搜索参数：数组按重复参数展开，空值不参与拼接 */
function appendQuery(search: URLSearchParams, key: string, value: unknown): void {
  if (value === undefined || value === null) {
    return;
  }
  if (Array.isArray(value)) {
    for (const item of value) {
      if (item === undefined || item === null) continue;
      search.append(key, String(item));
    }
    return;
  }
  search.set(key, String(value));
}

/** 判断响应体是否为统一错误结构 */
function isApiErrorResponse(value: unknown): value is ApiErrorResponse {
  if (typeof value !== "object" || value === null || !("error" in value)) {
    return false;
  }
  const body = (value as { error: unknown }).error;
  return typeof body === "object" && body !== null && typeof (body as ApiErrorBody).code === "string";
}

/** 把响应内容解析成 JSON，空体返回 undefined */
async function readJSON(response: Response): Promise<unknown> {
  const text = await response.text();
  if (text.trim() === "") {
    return undefined;
  }
  try {
    return JSON.parse(text) as unknown;
  } catch {
    // 非 JSON 响应（例如网关返回的纯文本）交给调用方按"没有结构化载荷"处理：
    // 成功响应会因此报 invalid_response，失败响应则用默认文案。
    return undefined;
  }
}

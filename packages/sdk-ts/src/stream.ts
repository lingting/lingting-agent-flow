/**
 * 事件流（SSE）入口。
 *
 * 生成代码只给出"地址 + 游标"，本文件负责把它变成可用的 EventSource 与帧解析：
 * 调用方不拼 URL、不拼 `last_event_id`、不自己解析帧协议。
 *
 * 与服务端的约定（`packages/sdk-go/apikit/stream.go`）：
 * - 每帧有 `id` 与 `data`，没有 `event:` 字段，因此默认的 message 监听即可收到；
 * - 游标既接受 `Last-Event-ID` 请求头，也接受 `last_event_id` 查询参数；新建的
 *   EventSource 不会自动带请求头，因此游标统一走查询参数；
 * - 无游标时服务端只推送"连接建立之后"写入的事件，历史由分页接口负责。
 */

/** 流式连接入口 */
export type SseEndpoint = {
  /** 事件流地址（含游标查询参数），用于自行构造 EventSource */
  url: string;
  /** 按已生成的地址建立 EventSource；游标由生成方法传入 */
  open(): EventSource;
};

/** 把一帧的 data 解析成事件；形状不符或不是 JSON 时返回 undefined */
export function parseEventData<T>(message: MessageEvent<string>): T | undefined {
  const data = message.data;
  if (!data) {
    return undefined;
  }
  try {
    return JSON.parse(data) as T;
  } catch {
    // 畸形帧不当作事件：宁可少一行，也不把无法解析的内容交给调用方。
    return undefined;
  }
}

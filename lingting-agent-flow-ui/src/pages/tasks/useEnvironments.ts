/**
 * 任务创建表单的环境查询。
 *
 * 环境数据全部来自 `GET /api/v1/environments?host_id=…`：
 *   - 执行节点未选择时不发起请求（`host_id` 是唯一节点定位方式，缺省会得到 400）；
 *   - 执行节点变化时重新查询，并清空与旧节点关联的环境与版本选择；
 *   - 加载中、查询失败、空列表是三种不同状态，查询失败不会被伪装成空列表。
 */
import { useCallback, useEffect, useRef, useState } from "react";

import { ApiError, type EnvironmentResponse } from "@agentflow/api";

import { api } from "@/lib/api-client";

/** 环境查询状态 */
export type EnvironmentQueryState =
  /** 执行节点尚未选择，未发起请求 */
  | { status: "idle"; environments: EnvironmentResponse[] }
  /** 正在查询当前节点上的环境 */
  | { status: "loading"; environments: EnvironmentResponse[] }
  /** 查询成功；列表可能为空，表示该节点还没有任何环境版本 */
  | { status: "ready"; environments: EnvironmentResponse[] }
  /** 查询失败；错误来自接口，不是空列表 */
  | { status: "error"; environments: EnvironmentResponse[]; error: string };

/** 把未知错误转成可读说明，保留服务端返回的业务提示 */
function describeError(error: unknown): string {
  if (error instanceof ApiError) {
    if (error.kind === "network") return "无法连接 AgentFlow 服务，请确认服务已启动。";
    if (error.kind === "timeout") return "环境查询超时，请稍后重试。";
    if (error.kind === "aborted") return "环境查询已取消。";
    return error.message;
  }
  return error instanceof Error ? error.message : "未知错误";
}

/**
 * 按执行节点查询环境。
 *
 * 返回值的 `status` 是唯一的状态判据：调用方不得把 `error` 当作空列表，也不得在
 * `idle` / `loading` 时提交一个前端猜测的环境配置。
 */
export function useEnvironments(hostID?: string): EnvironmentQueryState & { reload: () => void } {
  const trimmed = hostID?.trim() ?? "";
  const [state, setState] = useState<EnvironmentQueryState>({
    environments: [],
    status: "idle",
  });
  const [attempt, setAttempt] = useState(0);
  /**
   * 只接受最近一次请求的结果。
   *
   * 切换执行节点或重试时，旧请求的结果可能比新请求更晚到达；`AbortController` 处理
   * 大多数情况，这里的序号保证即使响应已经进入解析阶段，旧结果也不会覆盖新数据。
   */
  const requestRef = useRef(0);
  /**
   * 上一次查询使用的执行节点。
   *
   * 同一节点的刷新（例如构建结束后重新读取真实状态）必须保留上一份数据：清空列表会让
   * 详情面板与在途构建的结论一起被卸载，用户会看到界面闪断，也可能丢失刚收到的结论。
   */
  const hostRef = useRef("");

  const reload = useCallback(() => {
    setAttempt((value) => value + 1);
  }, []);

  useEffect(() => {
    const requestID = requestRef.current + 1;
    requestRef.current = requestID;
    if (!trimmed) {
      // 没有执行节点就没有可查询的环境：不发请求，也不保留上一个节点的数据。
      setState({ environments: [], status: "idle" });
      return;
    }
    // 执行节点来自选择器，是离散取值，不需要为中间输入做去抖。
    const controller = new AbortController();
    const hostChanged = hostRef.current !== trimmed;
    hostRef.current = trimmed;
    // 切换节点必须清空旧节点的数据；同一节点的刷新保留上一份真实数据。
    setState((previous) => ({
      environments: hostChanged ? [] : previous.environments,
      status: "loading",
    }));
    api.environmentQuery
      .list({ host_id: trimmed }, { signal: controller.signal })
      .then(({ data }) => {
        if (controller.signal.aborted || requestRef.current !== requestID) return;
        setState({ environments: data.records, status: "ready" });
      })
      .catch((cause: unknown) => {
        if (controller.signal.aborted || requestRef.current !== requestID) return;
        // 失败时保留上一份真实数据，并由调用方展示错误：刷新失败不等于"没有环境"。
        setState((previous) => ({
          environments: previous.environments,
          error: describeError(cause),
          status: "error",
        }));
      });
    return () => controller.abort();
  }, [attempt, trimmed]);

  return { ...state, reload };
}

# V5 路线图 · 类型化 Handler 与统一 TypeScript SDK

> 规则：`.steps` 路线图规范（版本 `README.md` → 门禁步骤 `s0/p0.md` → 小节 `p$k.md` 逐个生成 → 决策 `p$k_决策$m.md`）。
> 本文件是 V5 的唯一版本级来源；需求细节只引用，不复制；不含排期、工期与天次。
> 当前状态：s0 已通过；`s0/p2.md`（契约与运行时骨架）、`s0/p3.md`（响应与错误适配收口）、`s0/p4.md`（SSE 类型化
> 迁移）、`s0/p5.md`（只读接口批次）、`s0/p6.md`（资源写路径与任务执行批次）、`s0/p7.md`（环境 / 规划 / 需求 /
> 项目执行批次）、`s0/p8.md`（TypeScript SDK 生成）、`s0/p9.md`（前端全量迁移与手写 API 定义删除）、
> `s0/p10.md`（旧定义清理、生成门禁收口与文档同步）、`s0/p11.md`（s0 收口验收与生成器用例补齐）、
> `s0/p12.md`（SDK 错误码面与 SSE 帧解析收口）、`s0/p13.md`（文档同步与 V5 §5 静态验收勾选）、
> `s0/p14.md`（`local` 类别验收）、`s0/p15.md`（`e2e` 类别验收）、`s0/p16.md`（`frontend` 类别验收与
> V5 §5.4 第四条）、`s0/p17.md`（`selfcheck` 类别验收）已实现并通过验收；V5 §5 四条现已全部勾选。
> s0 路线裁决见 `s0/p1.md` 与 `s0/p1_决策1.md`（D1–D7）。

## 1. 作用与交付终点

V5 只解决一件事：**HTTP API 的定义、类型与调用只有一份来源——Go 后端。**

现状（详见 [`s0/p0.md`](s0/p0.md) §2）：Go 侧在 `internal/httpapi/routes.go` 手写 74 条路径模式、87 次方法注册、
87 个 `(w http.ResponseWriter, r *http.Request)` 处理函数；前端 `lingting-agent-flow-ui/src/lib/api/` 手写
124 个导出类型、73 条路径构造与 76 处请求调用。两份定义靠人工保持一致，`types.ts` 的注释已经在逐条
声明"与 Go 端某类型一一对应"。

V5 终态链路：

```text
Go Handler（类型化函数签名）+ @api 注释（只写 Method / Path）
        │
        ▼
Go Generator（go/ast + go/types 扫描，不执行 Handler）
        │
        ▼
API Metadata / IR（路由、参数来源、DTO、响应与错误语义、流式响应）
        │
        ├── routes.gen.go：路由注册 + 参数解析 + 响应/错误适配
        └── TypeScript SDK：方法、路径、请求/响应类型、错误、SSE 入口
        │
        ▼
Web 模块调用生成入口 / 前端只使用 SDK
```

交付终点（逐条可观察）：

1. 全部现有业务 API Handler 改写为类型化签名，不接收 `http.ResponseWriter` / `*http.Request`。
2. 路由注册、Path / Query / Body 解析、参数校验、状态码与错误映射全部由生成代码承担。
3. 前端不再存在任何与 Go 后端重复的 API 定义、Request / Response 类型或 Endpoint 清单。
4. 旧的 `internal/httpapi/routes.go` 路由表与 `lingting-agent-flow-ui/src/lib/api/` 手写定义全部删除。
5. 生成文件与源码一致性由命令与 CI 检出，不靠人工记忆。

**范围（必须完成）**：全量 Handler 重写、Go 注释 DSL、API Metadata / IR、Go 路由生成、TypeScript SDK 生成、
前端全面迁移、旧定义删除。

**明确不做**：

- 不设计或迁移鉴权（无鉴权声明、无鉴权元数据、无鉴权任务）。
- 不生成 Java SDK；不以更换 Web 框架为前提；不以 OpenAPI 文件代替 TypeScript SDK。
- 不只迁移部分 API，不保留旧 `net/http` Handler 作为备用实现，不保留手写注册表，不允许前后端两套 API 定义长期并存。
- 不借 V5 修改领域业务规则，不重构与 API、类型契约和 SDK 无关的模块。
- 不评估工期，不写排期与天次。

## 2. 引用源

| 源 | 位置 | 提供什么 |
|---|---|---|
| 接口契约 | [docs/http-api.md](../../docs/http-api.md) | 现有接口的路径、请求边界、状态码与错误语义；V5 迁移不得改变这些对外语义 |
| 架构边界 | [docs/architecture.md](../../docs/architecture.md) | 执行链路分层与状态收口；HTTP 入口之外不得改领域规则 |
| 包职责与依赖方向 | [docs/workspace.md](../../docs/workspace.md) | DSL 类型、生成器、生成产物的落点与依赖方向 |
| 前端约束 | [docs/frontend.md](../../docs/frontend.md) | API 调用、状态映射、单文件交付与前端测试约束 |
| 测试规范 | [docs/testing.md](../../docs/testing.md) | Case 模型、唯一执行入口 `agentflow-test`、真实依赖授权 |
| 工程约定与红线 | [AGENTS.md](../../AGENTS.md) | 语言、依赖准入、数据库约束、测试授权、文档同步 |
| 构建与门禁 | [Makefile](../../Makefile)、[.github/workflows/ci.yml](../../.github/workflows/ci.yml)、[docs/development.md](../../docs/development.md) | 格式、静态检查、前端门禁、产物校验与发布顺序 |
| 上一版本终态 | [.steps/V4-final.md](../V4-final.md) | V4 交付边界与遗留事项 |
| 现状事实基线 | [s0/p0.md](s0/p0.md) | 本次静态盘点的路由、Handler、DTO、特殊响应、前端 API 事实与证据路径 |

## 3. 进度表

- [x] **s0 门禁：现状基线与技术路线** —— 核实后端 74 条路径模式 / 87 次方法注册 / 87 个 `(w, r)` 处理函数、DTO 与特殊 HTTP 行为，以及前端 124 个类型、73 条路径与 76 处调用；裁决类型化签名、参数标记、错误映射、SSE 协议、IR 与 TS 映射、生成接入方式；只产出结论与方案，不写业务代码。〔验收见 [`s0/p0.md`](s0/p0.md) §6〕
- [x] **s0/p5 只读接口批次** —— 14 条纯 GET 路径（health / system/info / settings/config、overview 四条、事件时间线、执行记录读六条）迁入类型化路由；`apikit` 新增 200/503 探针响应 `Probe[T]` 与 IR `StatusProbe`；查询参数改由 `Query[T]` 标记结构体表达，缺省值与范围校验留在 Handler。〔验收见 [`s0/p5.md`](s0/p5.md) §6〕
- [x] **s0/p6 资源写路径与任务执行批次** —— 31 条路径（角色/项目/节点 6 条 + 任务链路 25 条）迁入类型化路由；`apikit` 新增固定 200 的 `Success[T]` 与受限执行结论错误 `Failed` / `NotPersisted`，`operation_result` 收口为类型化错误载荷；旧路由表剩 27 条、生成路由 57 条。〔验收见 [`s0/p6.md`](s0/p6.md) §6〕
- [x] **s0/p7 环境 / 规划 / 需求 / 项目执行批次** —— 27 条路径（环境 9 + 规划 11 + 需求 3 + 项目执行 4）迁入类型化路由；`apikit` 新增封闭结论码 `Concluded` 与固定 400 的 `InvalidRequest`，依赖缺失的 503 可声明专用错误码；旧路由表清空，生成路由 87 条与 `p0.md` 的 87 次方法注册对齐。〔验收见 [`s0/p7.md`](s0/p7.md) §6〕
- [x] **s0/p8 TypeScript SDK 生成** —— `internal/apigen` 新增 TS Builder，同一份 IR 产出 `packages/sdk-ts`（类型、方法、SSE 入口、生成清单）；`apikit.Field` 增加类型引用与取值来源，`Query[T]` 字段进入 IR；3 处 `json.RawMessage` 由 `APITypeOverrides()` 指向真实 domain 类型，未声明覆盖即生成失败；前端以 `workspace:*` 引用 `@agentflow/api`，`make gen-check` 可检出产物与源码不一致。〔验收见 [`s0/p8.md`](s0/p8.md) §6〕
- [x] **s0/p9 前端全量迁移与手写 API 定义删除** —— 87 个 `src/` 文件改从 `@agentflow/api` 取接口与类型；`src/lib/api/` 9 个文件（4851 行）全部删除，连接状态模块迁出到 `src/lib/api-connection/`；服务端枚举在消费模块内以"已知取值联合 + 未知取值原样展示"表达；15 处长耗时调用显式传 `LONG_RUNNING_CALL_OPTIONS`，SSE 改走 `api.eventStream.streamTaskEvents`；`tsc --noEmit`、`vp lint` 与前端生产构建通过。〔验收见 [`s0/p9.md`](s0/p9.md) §6〕
- [x] **s0/p10 旧定义清理、生成门禁收口与文档同步** —— 删除 `Deps.Shutdown`、`httpapi.ErrorResponse` / `ErrorBody`、`writeError`、13 个 `Code*` 别名与 `requestid.go` 转发层；`tests/unit/httpapi` 新增集中构造器把 `NewHandlers` → `apiroutes.Register` → `NewHandler` 接起来（旧路由表清空后用例此前全部落在 404 兜底）；`make check` 纳入 `gen-check`，CI 的 8 个构建类 Job 全部前置 `make gen`；`docs/{frontend,http-api,workspace,development}.md` 同步为已实现能力。〔验收见 [`s0/p10.md`](s0/p10.md) §6〕
- [x] **s0/p11 s0 收口验收与生成器用例补齐** —— 运行 `unit` 类别取得 p10 交接的真实通过率并修掉 11 条未通过：`apikit.Rule.matches` 的 `errors.As` 目标改为 `**T`（此前类型规则遇到 `*app.EnvironmentInitError` 必然 panic）、错误表把 `execution_not_persisted` 整组排到宽泛包装哨兵之前、`operation_result` 断言改为重新序列化后解码到具体类型、环境版本集合的 405 拆成只读装配 503 与写装配 405 两条用例；新增 `tests/unit/apigen`（27 条）覆盖 DSL 扫描、签名与占位符、响应标记、类型映射、错误表与生成确定性，补上 `p1.md` §12 的测试落点。〔验收见 [`s0/p11.md`](s0/p11.md) §6〕
- [x] **s0/p12 SDK 错误码面与 SSE 帧解析收口** —— `apikit.API` 增加错误代码集合（13 个 `Code*` 常量，不带状态码），`internal/apigen` 按"导出 + `Code` 前缀 + 字符串常量"提取并新增 `error_codes.gen.ts`（`API_ERROR_CODES` + `ApiErrorCode`），清单与摘要覆盖代码集合；前端三个手写错误码常量改为读生成取值，SSE 帧 JSON 解析从页面收回 SDK 的 `parseEventData`。只补齐 V5 §5 中不依赖运行测试的条目，未改测试、未运行测试。〔验收见 [`s0/p12.md`](s0/p12.md) §6〕
- [x] **s0/p13 文档同步与 V5 §5 静态验收勾选** —— `docs/http-api.md` 的接口清单补齐到全部 87 条方法与路径（此前只有 61 条，且环境与代码保存核验的路径参数名与真实路由不一致），新增概览汇总、任务容器与续跑资格、执行记录只读查询、事件时间线与 SSE、修复周期五块；`docs/frontend.md` §3 登记 `API_ERROR_CODES` / `ApiErrorCode` 与 `parseEventData` 的职责分工；`docs/workspace.md` 产物表补 `error_codes.gen.ts`。V5 §5.1、§5.2、§5.4 前三条与 §5.5 三条按静态复核结果勾选，§5.4 第四条（`pnpm check` 与前端用例）留待 `frontend` 类别小节。未改代码与测试、未运行测试。〔验收见 [`s0/p13.md`](s0/p13.md) §6〕
- [x] **s0/p14 `local` 类别验收** —— 本机集成用例 183 条（9 个分组）。静态核对显示本类别不导入 `internal/httpapi` / `internal/httpserver` / `apiroutes`，且依赖的 `app` / `domain` / `storage` / `sshclient` / `docker` / `execenv` / `testrunner` 在 V5 中零变更。经用户授权执行 `make gen` + `make test-cases TEST_KIND=local`（run-id `20261202t053902z-3deb`）：183 通过 / 0 失败 / 0 跳过 / 0 panic / 0 超时 / 0 异常，零残留 `passed`，耗时 6.9s；无失败、无代码改动。方案与静态核对见 [`s0/p14.md`](s0/p14.md) §3、§5。〔验收见 [`s0/p14.md`](s0/p14.md) §6、运行记录 §7〕
- [x] **s0/p15 `e2e` 类别验收** —— CLI 端到端 64 条。与本机其他类别不同，`internal/cli/task_workflow_client.go` 通过 `httpapi.PathTasks`（7 处）间接耦合 V5 的路径常量，是本机可跑类别里唯一与改动面有静态交集的一层；同时核对 CLI 的 `workflowAPIError` 与 `apikit.ErrorResponse` 的 JSON 契约一致。经用户授权执行 `make gen` + `make test-cases TEST_KIND=e2e`（run-id `20261202t054339z-7766`）：64 通过 / 0 失败 / 0 跳过 / 0 panic / 0 超时 / 0 异常，零残留 `passed`，耗时 1.1s；CLI 仍能解析 `error.code` / `error.message`，无失败、无代码改动。方案见 [`s0/p15.md`](s0/p15.md) §3、§5。〔验收见 [`s0/p15.md`](s0/p15.md) §6、运行记录 §7〕
- [x] **s0/p16 `frontend` 类别验收与 V5 §5.4 第四条** —— 前端 37 条用例（9 个领域分组）+ `pnpm check` + `check-frontend-clean.sh` + `pnpm build` + `make web-verify`。首轮 17 条失败定位出三类根因并全部修掉：SDK 在构造时固化 `fetch` 导致测试替身失效、请求体「删除空字段」断言与 p9 零值裁决冲突、Playwright 断言的占位文案在 11-24 的 `9b365f0` 已被删除；期间还修掉两处 V5 引入的真实回归（健康检查 503 被当作已连接、antd 静态 `message` 绕过 `App` 上下文）。经用户授权重跑：`pnpm check` 通过、`check-frontend-clean.sh` 通过（`vp fmt` / `vp lint --fix` 无残留改动）、`pnpm build` + `make web-verify` 通过、`frontend` 类别 37 通过 / 0 失败 / 0 跳过 / 零残留（run-id `20261202t065520z-c069`，`--parallel 4` 与 CI 同口径）。V5 §5.4 第四条据此勾选。〔验收见 [`s0/p16.md`](s0/p16.md) §6、运行记录 §7〕
- [x] **s0/p17 `selfcheck` 类别验收** —— 执行器与资源自检 71 条（`selfcheck` 3 / `resourcecheck` 9 / `concurrencycheck` 58 / `pilot` 1）。验证的是"验证手段本身"：跳过不计为通过、零残留终检、调度语义、真实服务进程启停。经用户授权执行 `make gen` + `make build` + `make test-cases TEST_KIND=selfcheck`（run-id `20261202t072253z-001c`）：68 通过 / 0 失败 / 3 跳过 / 0 panic / 0 超时 / 0 异常，零残留 `passed`，耗时 5.3s；3 条跳过（2 条 Unix 平台限制 + 1 条故意跳过）与方案预测完全一致；`pilot/server-shutdown` 以真实 `bin/agentflow.exe` 起进程、`/api/v1/health` 就绪、优雅关闭并完成资源自证，是 V5 唯一一处"生成路由被真实二进制加载"的验证点。无失败、无代码改动。方案见 [`s0/p17.md`](s0/p17.md) §3、§5。〔验收见 [`s0/p17.md`](s0/p17.md) §6、运行记录 §7〕

口径：

- 本表只列**已生成**的步骤；后续步骤在 s0 通过后按现状生成各自的 `p0.md`，不预写数量、编号与验收。
- 小节验收在 `p$k.md` 内勾选，整步验收在步骤 `p0.md` 内勾选；整步验收通过后才勾选本表对应行。
- 只有已验收才算完成：代码写完不等于验收通过。

## 4. 步骤与小节

- 每个步骤先出 `p0.md`（现状与边界），再由它按现状逐个生成 `p$k.md`（方案与执行记录）；`p0.md` 不写小节划分表、小节验收与小节级决策点。
- 一次会话只推进一个步骤，必要时只推进该步一到两个小节；跨步骤的改动先回到该步 `p0.md` 补记。
- s0 是门禁：s0 的路线裁决完成前，不开始任何 Handler 重写、路由生成或 SDK 生成。
- V5 不允许"先迁移一部分 API 再说"：迁移可以分批执行，但每一步都处于同一新体系内；版本结束前旧定义必须全部删除，不允许双轨并存。
- 需求或范围变化只更新本文件与当前步 `p0.md`，不改已确定的步骤编号。

## 5. 版本级验收

### 5.1 Handler 与 DSL

- [x] 现有全部 API（74 条路径模式 / 87 次方法注册，见 `s0/p0.md` §2.2）都有类型化 Handler；不存在只迁移部分接口的情况。
- [x] 业务 Handler 不接收 `http.ResponseWriter`、`*http.Request`、`http.Handler`、`http.HandlerFunc`；`net/http` 只用于生成的 Adapter、路由运行时与 Web 基础设施。
- [x] Handler 不通过 `r.URL.Query()`、`r.PathValue()`、`json.NewDecoder(r.Body)` 或 context 携带原始请求自行解析 HTTP 输入。
- [x] 函数签名完整表达 Path / Query / Body / Header / Cookie 与成功、特殊响应、错误返回；不以 `any` / `interface{}` 逃避类型声明。
- [x] `@api` 只声明 Method、Path 与必要的路由描述，不重复声明函数签名已表达的类型信息。
- [x] 生成器能发现全部 Handler；重复 Method + Path、非法 Method / Path、Path 占位符与 Path 参数不匹配均直接失败。
- [x] 特殊响应（SSE 等）有类型化表达，不以保留 `http.ResponseWriter` 规避迁移。

### 5.2 生成的 Go 注册代码

- [x] 全部路由注册、Path / Query / Body 解析、参数校验、响应序列化与错误映射由生成代码承担；Web 模块只调用统一生成入口。
- [x] `internal/httpapi/routes.go` 的手写路由表被生成物取代；不存在新旧两套路由定义，也不使用 `init()` 或 blank import 收集。
- [x] 现有特殊行为逐条保留：`Allow` 与 JSON 405、JSON 404、Path 标识校验、依赖缺失 503、`201` / `202` / `204`、SSE 响应头与心跳、断线游标、服务关闭、错误响应中的 `operation_result`、请求 ID。405 文案与依赖/方法的判定顺序按
  [`s0/p1_决策1.md`](s0/p1_决策1.md) D6（全量依赖优先、文案统一推导）调整，`Allow` 取值不变。
- [x] 生成物可重复生成：连续两次生成结果一致，重新生成后工作区无差异。

### 5.3 TypeScript SDK

- [x] SDK 覆盖全部 API：方法、路径、Path / Query / Body 参数、请求与响应类型、错误响应、特殊响应与 SSE 入口。
- [x] Required / Optional / Nullable 语义与 Go `encoding/json` 的实际行为一致（含指针、`omitempty`、`time.Time`）。
- [x] 无法准确映射的 Go 类型（自定义序列化、不透明类型、内嵌 domain 类型）不会静默猜测：要么准确生成，要么显式失败或要求 Schema Override。
- [x] SSE 有类型化入口，调用方不需自行拼 URL 或逐帧解析协议。

### 5.4 前端

- [x] 所有业务页面、Hooks 与测试只使用生成 SDK；服务端 Request / Response 类型不再来自手写 `types.ts`。
- [x] 不再维护手写 Endpoint / Path 清单，调用代码中不存在自行拼接的 `/api/v1/...` 路径。
- [x] 不通过 `any`、强制类型断言或重复转换掩盖 SDK 类型不一致。
- [x] `pnpm check`、前端生产构建与前端用例通过（测试按 `docs/testing.md` 的授权规则在验证会话中执行）。

### 5.5 生成与门禁

- [x] `Makefile` 目标与 CI 能检出"源码已改但生成文件未更新"：重新生成后 `git diff --exit-code`（或等价比较）失败即门禁失败。
- [x] DSL 扫描完整性、签名与占位符匹配、Query / Body 解析、Go→TS 映射、JSON 契约、Optional / Nullable、特殊响应与 SSE、错误映射、注册结果一致性都有可观察的用例或检查。
- [x] 实现完成后按文档约定同步 `docs/http-api.md` 与 `docs/frontend.md`（代码编辑期间不改文档）。

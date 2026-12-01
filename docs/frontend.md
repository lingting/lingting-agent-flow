# 前端与 Web 交付

本文件描述前端工程约束，以及「前端产物如何随单个 Go 可执行文件交付」的规则。服务端启动顺序与后台
服务注册见 [workspace.md](workspace.md)，发布流程见 [release.md](release.md)。

## 1. 工程约束

- 前端根目录固定为仓库根目录下的 `lingting-agent-flow-ui/`，与 Go 代码不共享模块。
- 组件库固定为 `lingting-react-ui@2026.10.0`，必须精确锁定版本；不得升级、降级或替换为其他版本，也
  不得绕开该库另建一套 UI 设计体系。
- 依赖管理与构建工具固定为 pnpm 与 Vite+（`vp dev` / `vp build` / `vp lint` / `vp test`）。
- 组件选择优先级为 `lingting-react-ui` → Ant Design Pro Components → Ant Design。Ant Design 组件必须在
  确认前两级没有等效能力后才直接使用；任务列表必须使用 `ExTable` 承载分页、筛选与加载状态。
- 参考项目为 `lingting-ai-gateway`（本地 `D:\code\lingting\lingting-ai-gateway\lingting-ai-gateway-ui`）。
  重要布局、路由与导航实现必须先阅读其真实源码，再决定借鉴点；不得只按文档推测，也不得复制只对其
  自身生效的别名、SDK workspace、代理端口与构建模式。
- 导航、页面标题与当前路由高亮必须由同一份路由元数据派生，禁止在多处重复定义路径与标题。
- 前端不直接访问 SQLite，不执行 SSH、Docker、Git 或 Pi 命令，也不承载工作流状态迁移。
- 不得使用虚构数据伪装真实业务状态，不得渲染会使用户误以为业务功能已可用的操作入口。

## 2. 状态与操作可用性

- 任务页面的状态标签必须由 `src/pages/tasks/status.ts` 的单一映射派生，取值与 Go 端 `domain.TaskStatus`
  一一对应；禁止新增前端状态名，也禁止把 `queued` 或中间状态显示为成功或失败。
- 操作可用性必须依据接口返回的 `status_finished` 判定：已停止执行的任务（`completed`、`failed`、
  `cancelled`）不可取消但可以删除，其余状态可以取消但不可删除。
- `status_terminal` 只表达"是否终态"（`completed`、`cancelled`），不得用它代替删除判定。
- 不得在前端伪造状态或跳过服务端校验。
- 环境管理内嵌在设置页（`src/pages/settings/`），不再有独立的环境路由与导航入口。环境可用性只能取自
  服务端返回的 `usable` / `usable_for_remote_task`，不得由版本号、`image_ref`、最新版本或节点名称推断；
  构建是否在途、是否失败、结果是否不确定都必须按服务端返回展示，`202`（已受理）不得显示为构建成功。
- 环境版本只追加：编辑动作只能提交新版本，界面不得暗示可以修改历史版本的 Dockerfile 或构建结果。

## 3. API 调用

- 所有请求必须经由生成 SDK `@agentflow/api` 发出：唯一客户端实例在
  `lingting-agent-flow-ui/src/lib/api-client.ts`（导出 `api`），页面与 Hooks 从 SDK 取接口、类型与
  `ApiError`，不得直接调用 `fetch`，也不得各自解析 JSON 或错误。
- 不得在前端重新定义服务端 Request / Response 类型，也不得维护手写 Endpoint / Path 清单；路径、参数
  与类型一律来自 SDK（`make gen` 由 Go Handler 生成）。
- 源码固定使用同源相对 API 路径（例如 `/api/v1/health`），禁止在生产构建中硬编码 `localhost`、开发
  端口、局域网 IP 或后端完整 URL。
- 连接状态只能来自真实健康检查响应，禁止使用固定假数据；首次检查完成前不得显示已连接。连接指示器
  只表示 AgentFlow HTTP API 的可用性，不得表达为 SSH、Docker、远程机器或 Pi Agent 已连接。连接状态的
  React 侧状态机在 `src/lib/api-connection/`，健康检查调用的是 `api.health.check`。
- 服务端枚举在 SDK 中是 `string`：展示层需要的"已知取值 → 中文标签"映射由消费模块本地声明联合类型，
  未知取值必须原样展示并给出兜底文案，不得映射成成功或失败。
- 长耗时接口（启动、执行、规划分析、环境构建等远程副作用）必须显式传
  `src/lib/api-client.ts` 的 `LONG_RUNNING_CALL_OPTIONS`（`timeoutMs: 0`），不得依赖 SDK 默认 10 秒超时：
  默认值会让远程操作在 10 秒后被中断，留下"未知状态"现场。
- 错误码取值来自 SDK 的 `API_ERROR_CODES`（由 Go 端 `apikit` 的 `Code*` 常量生成，产物是
  `error_codes.gen.ts`），页面不手写错误码字面量。`ApiError.code` 仍是 `string`：服务端保留未知取值，
  `ApiErrorCode` 只描述"当前服务端会返回哪些码"，不约束 `code`，因此新增错误码不会变成前端类型错误。
- SSE 的帧解析由 SDK 的 `parseEventData` 承担，页面只做本页依赖的业务形状校验与任务归属判定。
  游标与地址由生成的流式方法（例如 `api.eventStream.streamTaskEvents`）给出，调用方不拼 URL、不拼
  `last_event_id`、也不自己 `JSON.parse` 帧内容。

## 4. 开发模式

- 开发模式保留两个进程：Vite+ 开发服务器负责页面热更新，Go HTTP 服务负责 API。
- Vite+ 的 `/api` 代理只作用于开发环境，代理目标通过 `AGENTFLOW_DEV_API_TARGET` 或开发配置设置。

## 5. 单文件交付

- 生产模式只交付一个 Go 可执行文件：API 与前端静态资源由同一进程提供，前端构建产物通过 `//go:embed`
  嵌入，禁止要求用户在发布后手工复制 HTML、CSS 或 JavaScript。
- 前端构建输出目录固定为 `internal/webui/dist/`；该目录必须保留 `.gitkeep`，使全新检出的仓库仍满足
  `go:embed` 的编译要求。缺少真实构建产物时不得静默返回空白页面。
- 仓库根目录 `Makefile` 的 `release` 是唯一推荐的单文件生产构建入口，必须先构建前端再编译 Go；禁止先
  编译 Go 再构建前端，否则二进制中会残留旧 UI。
- 正式构建缺少 `index.html` 时必须失败，不得产出空白页面或仅含占位资源的可执行文件。
- `agentflow server` 默认开启 `RequireWebUI`，使缺少前端产物的二进制在启动阶段直接失败；只有开发模式
  （页面由 Vite+ 提供）才允许显式 `--require-web-ui=false`。

## 6. 服务入口与请求分发

- `agentflow server` 是 Web 服务与后台服务的唯一启动入口：同一进程内依次初始化配置、数据库与后台
  服务，再启动 HTTP 服务，并由同一处生命周期代码负责启动失败清理与优雅关闭。
- 启动顺序固定为：配置 → 日志与公共依赖 → 数据库 → 后台服务 → HTTP 服务；关闭顺序相反。任一必需
  组件失败或关键后台服务异常退出时，已启动组件必须按逆序清理，不留监听端口与 goroutine。
- 数据库是必需组件：初始化失败时服务必须返回错误并停止启动，不得带着未初始化的存储在后台服务或
  HTTP 层继续运行。
- 后台服务通过 `internal/lifecycle` 的 `Service` 契约（`Name` / `Start` / `Stop`）注册，启动顺序与注册
  顺序一致，停止顺序相反；禁止在 HTTP Handler 内创建长期运行的后台服务。
- 所有后端接口必须使用 `/api` 前缀，当前版本挂在 `/api/v1` 下；新增接口不得使用 `/api` 之外的路径空间。
- API 路径判定必须按路径段边界进行（`/api`、`/api/...`），禁止用 `strings.HasPrefix(path, "/api")`
  之类的判断，否则 `/apiary`、`/apix` 会被误判为 API。
- 请求分发顺序固定为：API 保留路径 → 真实存在的静态资源 → 缺失静态资源 404 → 只有符合页面规则的
  GET/HEAD 请求才允许 SPA 回退到 `index.html`。非 GET/HEAD 的页面请求返回 405，不得回退为 HTML。
- `/api` 与 `/api/...` 是保留路径空间，永远不能回退为 `index.html`；`/api` 本身返回 API 风格的错误响应，
  `/api` 下的未知路径也必须返回统一 JSON 错误。
- 静态资源以文件系统真实存在为准；`assets/` 目录下的路径即使没有扩展名也视为资源，缺失时必须返回
  404，不得伪装成成功的 HTML。带内容哈希的产物使用长期缓存，`index.html` 使用重新验证策略。

## 7. 前端测试

- 前端测试位于 `lingting-agent-flow-ui/tests/`，测试产物写入操作系统临时目录下的随机唯一目录并保留，
  不得自动清理。
- 不得声称未运行的测试已经通过；跳过与失败必须如实报告。测试授权的通用规则见 [testing.md](testing.md)。

## 8. 需求工作台

需求工作台（`/planning`）是 M3 交付的前端页面，围绕规划会话与两阶段分析展开；本阶段不提供方案
确认与正式任务生成。

### 8.1 结构

```text
src/pages/planning/
├── PlanningWorkbenchPage.tsx        页面编排：只组织面板，不实现请求与状态迁移
├── planning.ts                      纯函数：状态展示、操作可用性、错误分类、快照字段、节点判定
├── hooks/
│   ├── usePlanningSessions.ts       当前项目的会话列表与新建会话
│   ├── usePlanningSessionFacts.ts   会话、消息与方案版本（服务端事实，唯一数据源）
│   ├── usePlanningAnalysisRun.ts    提交需求、两阶段分析、显式重试与放弃
│   └── usePlanningWorkbench.ts      选择状态（项目 → 会话 → 执行节点）与刷新编排
└── components/                      上下文、会话状态、消息、输入框与 Revision 预览面板
```

- 会话状态、消息与 Revision 一律来自服务端读取；动作结束后重新读取，不用请求返回值就地拼装界面。
- 切换 Project 会清空当前会话、消息与 Revision 的页面上下文，不使用浏览器存储替代服务端事实。

### 8.2 API 接入

- 规划接口来自 SDK 的 `planningSession` / `planningAnalysis` / `requirement` 资源分组（会话、消息、
  方案版本、`analyze`、`retryAnalysis`、`abandon`），页面不直接调用 `fetch`，也不拼路径。
- `POST .../analysis` 与 `POST .../analysis/retry` 是同步长请求：显式使用 `timeoutMs: 0`，且不传
  调用方取消信号，页面卸载不会取消仍在服务端执行的模型调用。
- 错误分类沿用统一 `ApiError`：`409` 表示执行权或状态冲突，`503` 表示规划能力不可用，网络中断与
  超时表示"结果无法确认"，三者都不得显示成模型执行失败。

### 8.3 状态与操作可用性

- 状态取值来自服务端：`active` / `analyzing` / `preview_ready` / `confirmed` / `abandoned` /
  `failed`；未知取值原样展示，不映射成成功或失败，也不开放写操作。
- 追加需求只在 `active` / `preview_ready` 开放；`failed` 只提供显式重试，`confirmed` /
  `abandoned` 只读，放弃规划只调用正式接口。
- 执行节点优先取会话已绑定的值，其次是项目 `default_host_id`；两者都没有时必须由用户显式选择，
  页面不自动选中列表中的第一个节点，已绑定的节点不允许改指。
- 分析进行中禁止重复提交；服务端仍为 `analyzing` 但页面没有在途请求时，只展示现场并提供显式恢复，
  不自动重发。

### 8.4 测试约定

- 单元测试（`tests/unit/planning.test.ts`）覆盖接口路径与请求体、`409` / `500` / `503` / 网络错误
  分类、长请求越过默认超时不被中断、状态与操作可用性、执行节点判定、Revision 选择与预览字段。
- 浏览器测试（`tests/e2e/planning-*.spec.ts`）用 `tests/e2e/planning-backend.ts` 提供的受控后端
  拦截规划接口，不调用真实模型；覆盖完整闭环、失败与重试、并发冲突、网络中断、执行节点选择、
  空状态、未知状态、只读状态与桌面 / 窄屏布局。

## 9. 需求页与项目执行面板

M5 交付两块前端能力：项目页的执行面板，以及独立的需求页；M6 在需求页补上停止任务与删除需求两项
收尾操作。

### 9.1 结构

```text
@agentflow/api 的 projectExecution / requirementProgress 分组   项目执行、项目任务与需求进度接口
src/pages/projects/
├── ProjectExecutionPanel.tsx               抽屉：执行状态、开始/停止、按顺序的任务列表
├── projectExecution.ts                     状态与阻塞原因的展示映射（未知取值原样展示）
└── useProjectExecution.ts                  执行状态读取与开始/停止动作
src/pages/requirements/
├── RequirementsPage.tsx                    需求列表 + 需求详情 + 进度面板 + 操作编排
├── RequirementActionsPanel.tsx             停止任务、删除需求与删除二次确认弹窗
├── requirementActions.ts                   删除准入、停止范围与错误分类的纯函数
├── useRequirementActions.ts                停止 / 删除动作与结果未知处理
└── useRequirementProgress.ts               需求进度读取
```

- 导航新增「需求」页（`/requirements`）；项目页的行操作「执行」打开项目执行面板。
- 需求页支持深链接：`/requirements?requirement_id=…` 直接打开某个需求；项目执行面板用该链接跳转。
- 需求内的任务可深链接到任务页：`/tasks?task_id=…` 打开对应任务的真实执行记录。

### 9.2 事实来源与交互

- 执行状态、任务顺序、进度计数与阻塞原因全部来自服务端；页面不推断"是否已启动/已停止"，
  也不重排任务。
- 开始 / 停止提交后重新读取服务端状态；网络中断或超时只提示"结果未知"并重新查询，**不自动重发**
  有副作用的请求。
- `409`（项目已在执行 / 没有执行 / 没有待执行任务）、`412`（队首需人工处置 / 前置条件不满足）、
  `503`（服务或调度器未装配）分别展示，不折叠成同一句"操作失败"。
- 开始按钮在"已持有执行权 / 有任务在执行 / 被阻塞 / 没有待执行任务"时禁用并给出原因；停止按钮在
  "已请求停止 / 当前没有执行"时禁用并给出原因。
- 项目状态为阻塞时展开阻塞任务与稳定原因（失败、待核验、取消、暂停、取消请求、现场未收敛）。
- 未知状态取值与未知阻塞原因码原样只读展示，不映射成成功或失败。

### 9.3 停止任务与删除需求

- **停止**只作用于当前需求下仍在执行的任务，复用既有 `POST /api/v1/tasks/{taskID}/cancel`：
  `queued` 任务不需要为了删除先被取消，`cancelling` 状态只展示"停止中"，不重复提交；停止请求发出后
  立即重新读取需求、任务与进度，页面不提供项目级 `/cancel` 入口（避免顺手取消同项目其他需求的任务）。
- **删除**调用 `DELETE /api/v1/requirements/{requirementID}`，且必须先通过二次确认弹窗。弹窗内固定
  展示需求标题与标识、关联任务数量、各任务真实状态，以及三条边界：需求与任务只从默认视图隐藏、执行
  历史（Step / Attempt / Session / Event / CodeSave 与容器记录）仍保留、Git 不回滚且容器不被自动
  处置。
- 删除按钮只在全部任务状态都属于 `queued` / `completed` / `failed` / `cancelled` 时可用；执行中、
  `cancelling`、`paused`、`recovery_required` 与任何未知状态都禁用并给出与该状态匹配的原因，页面不
  保留"可点击但必然失败"的入口。
- 删除成功后清空当前需求选择、从默认列表移除并刷新项目需求列表；请求 `409` 或连接中断后重新读取服务端
  事实，按真实状态更新按钮可用性，**不自动重发**删除请求；结果未知时明确提示并允许再次查询。
- 切换需求会清除上一条需求的错误说明与在途标记，不把旧状态带到新需求。

### 9.4 明确不提供

- 不提供提前启动某个后续任务、调整需求内顺序或跳过前序任务的入口。
- 不提供"删除后自动重新规划""删除后自动回滚 Git""删除后自动处置容器"的入口。
- 项目执行状态接口没有全局并发上限 / 在跑任务数的出口，页面因此不展示这类数字。

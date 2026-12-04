# AgentFlow V5 最终工程状态

> **文档状态**：V5 收口文档（s0 门禁 → p2–p17 小节 → 五类类别验收）。
> **阶段文档状态**：V5 阶段文档（`.steps/v5/**`，含版本 `README.md` 与 s0 的 `p0`–`p17`）已随 V5 收口移除；
> 本文保留正文与结论，原文中指向阶段文档的链接已改为纯文本，需要细节时用 Git 历史（被删提交之前可查）。
> **核实基线**：`master` HEAD `f4e46c1` 的工作区代码、`Makefile`、`.github/workflows/ci.yml`、
> `.github/scripts/`、`tests/` 结构、生成产物（`make gen` 的输出）与 `.test-artifacts/` 的五次类别运行产物。
> **使用规则**：本文只记录最终状态，不记录逐步开发过程。凡写"已交付"的能力，都能在代码、命令或报告
> 字段中指向具体位置；证据不足或本次未获授权执行的条目一律列入 §7 遗留事项。

---

## 1. 定位

V5 只解决一件事：**HTTP API 的定义、类型与调用只有一份来源——Go 后端。** 它不改产品能力、不改数据库
Schema、不改领域规则，也不引入鉴权。

```text
Go Handler（类型化函数签名）+ @api 注释（只写 Method / Path）
        │
        ▼
internal/apigen（go/packages + go/ast，不执行 Handler）
        │
        ▼
apikit.API（IR：路由、参数来源、DTO、响应与错误语义、流式响应）
        │
        ├── packages/sdk-go/apiroutes：路由注册 + 参数解析 + 响应/错误适配
        └── packages/sdk-ts（@agentflow/api）：方法、路径、请求/响应类型、错误码、SSE 入口
        │
        ▼
前端只通过 @agentflow/api 调用接口
```

四条终态事实（收口后成立）：

1. 87 次方法注册 / 74 条路径模式全部由类型化 Handler 承担，业务 Handler 不接收 `http.ResponseWriter`
   或 `*http.Request`，也不自行解析 HTTP 输入。
2. `internal/httpapi/routes.go` 的手写路由表已不存在，文件只剩路径参数名与动态段常量；路由注册由生成物
   `packages/sdk-go/apiroutes` 承担，装配点只有 `internal/httpserver/server.go` 一处。
3. `lingting-agent-flow-ui/src/lib/api/`（9 个文件）已删除，前端不再有任何与 Go 后端重复的 API 定义、
   Request / Response 类型或 Endpoint 清单。
4. 生成产物不入库，`make gen` 是构建、检查与 CI 的前置；`make gen-check` 证明当前源码能重新产出当前产物。

---

## 2. 已交付能力

### 2.1 Handler 与 DSL

| 项 | 事实 | 证据 |
|---|---|---|
| 类型化 Handler | 31 个导出结构体；87 个导出方法与注册次数一一对应，另有 31 个 `Availability()` | `internal/httpapi/*_typed.go`、`handlers.go` |
| `@api` 声明 | 87 条，只写 `Method` 与 `Path` | `internal/httpapi/*.go` 的 `// @api` |
| 参数标记 | `Path[T]` 102、`Query[T]` 12、`Body[T]` 14、`OptionalBody[T]` 14 | `packages/sdk-go/apikit/param.go` |
| 未接入的参数来源 | `Header[T]` 运行时已接入但无使用者；`Cookie[T]` 只有类型契约，`Cookie` 参数会让生成失败 | `packages/sdk-go/apikit/param.go`、`internal/apigen/signature.go` |
| 成功响应标记 | `Success` 68、`Created` 7、`Accepted` 6、`NoContent` 3、`Status` 1、`Probe` 1、`EventStream` 1 | `apikit/` |
| 受限结论错误 | `Failed` / `NotPersisted` / `Concluded` / `InvalidRequest`；`operation_result` 为类型化载荷 | `apikit/errors.go` |
| 无原始 HTTP 输入 | 包内无 `ResponseWriter`、`*Request`、`r.URL.Query()`、`r.PathValue()` | 全包检索 |
| DSL 校验 | 重复 Method + Path、非法 Method / Path、占位符不匹配、未知类型参数、`Cookie` 参数均生成失败 | `internal/apigen/dsl.go`、`signature.go` |

### 2.2 生成器、IR 与依赖准入

| 项 | 事实 | 证据 |
|---|---|---|
| 生成器 | `internal/apigen` 13 个文件：加载、DSL 扫描、签名解析、类型图、IR、两个 Builder、错误码、覆盖 | `internal/apigen/*.go` |
| 入口 | `cmd/agentflow-gen`（`make gen` / `make gen-check`），`-inspect` 核对类型加载能力 | `cmd/agentflow-gen/main.go` |
| IR | `apikit.API` 四组字段：`Routes` / `Types` / `Errors` / `Codes`；只含字符串与枚举 | `apikit/ir.go` |
| 产物规模 | 87 条路由、134 个类型、108 条错误规则（107 条哨兵 + 1 条类型规则）、13 个错误代码 | `make gen` 输出；两份 `gen.manifest` |
| 错误映射 | `apikit.NewErrorTable` 是唯一映射表，更具体的哨兵在前；未命中一律 500 + `internal_error` | `httpapi/error_mapping.go` |
| 类型覆盖 | 3 处 `json.RawMessage` 由 `APITypeOverrides()` 指向真实 domain 类型；未声明即生成失败 | `internal/httpapi/type_overrides.go` |
| 生成确定性 | 清单带 `digest sha256:` 行；连续两次生成字节一致；`-check` 不写盘 | `internal/apigen/run.go` |

**依赖准入记录（`golang.org/x/tools`）**

| 项 | 内容 |
|---|---|
| 依赖 | `golang.org/x/tools v0.45.0`（直接依赖）；`golang.org/x/mod v0.36.0` 等为间接依赖 |
| 用途 | 仅生成期：`go/packages` 加载 `internal/httpapi` 及其依赖并读取 `go/types` 信息。`apikit`、`httpapi`、`server` 与产品运行路径均不引用它 |
| 为何不用标准库 | 模块模式下 `go/importer` 无法稳定解析跨包与外部依赖 |
| 来源与维护 | Go 官方仓库（The Authors of Go），随 Go 工具链持续维护 |
| 许可证 | BSD-3-Clause（`golang.org/x/tools@v0.45.0/LICENSE`） |
| 版本约束 | 要求 Go 1.25.0 及以上（仓库 `go 1.25.7`），与现有依赖兼容 |
| 升级约束 | 升级可能改变类型加载行为：升级后必须重新 `make gen` 并确认生成结果一致 |
| 记录位置 | 本节与 `go.mod` 的注释 |

### 2.3 生成的 Go 路由注册

- `packages/sdk-go/apiroutes/routes.gen.go`（生成，不入库）：逐接口的 `apikit.RouteSpec`——Method、Path、
  `PathParams`、`Availability`、`Streaming` 与调用 Handler 的闭包。
- `apikit.Register` 承担全部运行时职责：Path / Query / Body 解析与校验、依赖可用性前置检查、405 与
  `Allow` 推导、JSON 404、成功响应序列化、错误映射与日志（只记一次）、SSE 适配。
- 装配点唯一：`internal/httpserver/server.go` 的 `deps.MountRoutes` 显式传入 `httpapi.Handlers` 与
  `apikit.Options{Logger, Shutdown, Errors}`；不使用 `init()`，不使用 blank import。
- 保留的特殊行为：`Allow` 取值按方法集合生成（存在 GET 时追加 HEAD，流式路径不追加）、JSON 404 /
  405、Path 标识校验先于方法判定、依赖缺失 503、`201` / `202` / `204`、SSE 响应头与心跳、断线游标、
  服务关闭信号、错误响应中的 `operation_result`、`X-Request-Id`。
- `internal/httpapi/routes.go` 只剩 14 个路径参数名常量与对应的 `match*` 动态段常量，是占位符拼写的
  唯一来源。

### 2.4 TypeScript SDK（`@agentflow/api`）

| 产物 | 内容 | 入库 |
|---|---|---|
| `types.gen.ts` | 134 个导出类型；Required / Optional / Nullable 按 `encoding/json` 实际行为映射 | 生成 |
| `api.gen.ts` | 87 个方法、31 个资源分组、`eventStream.streamTaskEvents` SSE 入口 | 生成 |
| `error_codes.gen.ts` | `API_ERROR_CODES`（13 个取值）与 `ApiErrorCode` 类型 | 生成 |
| `gen.manifest` | 87 条路由 + 134 个类型 + 108 条错误规则 + 13 个错误代码 + digest | 生成 |
| `{client,stream,index}.ts` | 手写运行时：transport、`ApiError`、`CallOptions`、SSE 客户端、`parseEventData` | 手写 |

- SDK 覆盖全部接口：方法、路径、Path / Query / Body 参数、请求与响应类型、错误响应、特殊响应与 SSE。
- `ApiError.code` 保持 `string`：服务端保留未知取值，不把错误码收窄成封闭联合。
- `fetch` 在每次请求时解析，不在构造传输层时固化，测试替身与运行期 polyfill 都能生效。
- `Probe` 类接口把 `200` / `503` 都当成功返回，调用方必须读 `status`（当前只有 `/api/v1/health`）。

### 2.5 前端迁移

- `src/lib/api/`（9 个文件、4851 行）全部删除；连接状态模块迁出到 `src/lib/api-connection/`。
- 86 个 `src/` 文件与 13 个 `tests/` 文件改从 `@agentflow/api` 取类型与方法；SDK 实例与长耗时调用选项
  集中在 `src/lib/api-client.ts`（`api`、`LONG_RUNNING_CALL_OPTIONS = { timeoutMs: 0 }`）。
- 服务端枚举在消费模块内以"已知取值联合 + 未知取值原样展示"表达，不在 SDK 里伪造封闭集合。
- SSE 改走 `api.eventStream.streamTaskEvents(...).open()`，帧 JSON 解析收回 SDK 的 `parseEventData`。
- 前端 `package.json` 以 `workspace:*` 引用 `@agentflow/api`；`src/` 与 `tests/` 内不存在自行拼接的
  `/api/v1/...` 调用路径（现存字面量只在注释与 e2e 的 `page.route` 拦截器里）。

### 2.6 生成与门禁

- `make gen`：生成 6 个文件（`routes.gen.go`、两份 `gen.manifest`、`types.gen.ts`、`api.gen.ts`、
  `error_codes.gen.ts`）；`fmt` / `fmt-check` / `vet` / `build` / `serve` / `release*` 全部以 `gen` 为前置。
- `make gen-check`：不写盘，重新渲染后与磁盘逐字节比对；缺文件或内容不同都失败。
- `make check` = `fmt-check` + `vet` + `gen-check` + `build`，不执行任何测试。
- CI：`go-static` 在 `make gen` 后执行 `make gen-check` 与静态检查；`go-inventory`、`cases-unit`、
  `cases-local`、`cases-e2e`、`ui-test`、`ui-gates`、`real-tests` 各自前置 `make gen`；`cases-selfcheck`
  走 `make build`（其前置为 `gen`）。产物不入库，因此不存在"源码已改、生成未更新"的静默状态。
- `docs/` 已按实现同步：`docs/frontend.md` 登记 `API_ERROR_CODES` / `ApiErrorCode` / `parseEventData` 的职责
  分工；`docs/workspace.md` 补生成物边界与 `error_codes.gen.ts`；`docs/development.md` 补
  `gen` / `gen-check` 与"新增接口不写路由表"的流程。（原 `docs/http-api.md` 的接口清单已在 V6 p3 删除，
  接口契约以 Go Handler 签名与 `@api` 注释为唯一来源。）

### 2.7 测试与验收

V5 新增 `tests/unit/apigen/`（27 条 Case）：DSL 扫描完整性、重复与非法定义硬失败、签名与占位符匹配、
响应标记与状态语义、Go→TS 类型映射（含 `time.Time` 与指针陷阱）、错误表顺序与错误码集合、生成确定性、
清单与 `-check`。注册表当前 1764 条 Case / 51 个分组。

| 类别 | 条数 | 结论 | 产物 |
|---|---|---|---|
| `unit` | 1361（18 个分组） | 1354 通过 / 0 失败 / 7 跳过 | `.test-artifacts/p11-accept/20261130t123009z-910b/report.json` |
| `local` | 183（9 个分组） | 183 通过 / 0 失败 / 0 跳过 / 零残留 | `.test-artifacts/20261202t053902z-3deb/report.json` |
| `e2e` | 64 | 64 通过 / 0 失败 / 0 跳过 / 零残留 | `.test-artifacts/20261202t054339z-7766/report.json` |
| `frontend` | 37（9 个分组） | 37 通过 / 0 失败 / 0 跳过 / 零残留 | `.test-artifacts/20261202t065520z-c069/report.json` |
| `selfcheck` | 71（4 个分组） | 68 通过 / 0 失败 / 3 跳过 / 零残留 | `.test-artifacts/20261202t072253z-001c/report.json` |
| `real` | 32（6 个分组） | **未执行**（需真实设备与单独授权） | 无 |

- `unit` 的 7 条跳过全部是"本机不允许创建符号链接"的平台限制，CI 的 `ubuntu-latest` 上会真实执行。
- `selfcheck` 的 3 条跳过是 2 条 Unix 平台限制 + 1 条故意跳过（验证"跳过必须带原因且不计为通过"）。
- 前端门禁与类别同批通过：`pnpm check`、`check-frontend-clean.sh`、`pnpm build` + `make web-verify`。
- `pilot/server-shutdown` 以真实 `bin/agentflow` 起进程、探测 `/api/v1/health` 并优雅关闭，是唯一一处
  "生成路由被真实二进制加载"的验证点。

---

## 3. 命令与目录

```bash
make gen                      # 生成 Go 路由注册与 TypeScript SDK（产物不入库）
make gen-check                # 核验磁盘产物与当前源码一致，不写盘
make check                    # 非测试门禁：fmt-check + vet + gen-check + build
make test-cases TEST_KIND=unit|local|e2e|selfcheck|frontend
AGENTFLOW_REAL_TESTS_GRANTED=true make test-real   # 真实分组（32 条，需授权与真实设备）
./bin/agentflow-test --list   # 列出已注册 Case（不执行）
```

| 路径 | 职责 | 入库 |
|---|---|---|
| `cmd/agentflow-gen/` | 生成器入口 | 手写，入库 |
| `internal/apigen/` | 扫描、校验、IR、Go Builder、TS Builder、错误码提取 | 手写，入库 |
| `internal/httpapi/*_typed.go` | 类型化 Handler、DTO 与转换函数、错误表、类型覆盖 | 手写，入库 |
| `packages/sdk-go/apikit/` | 标记类型、响应语义、错误模型与映射表、路由运行时、SSE 适配、IR 结构 | 手写，入库 |
| `packages/sdk-go/apiroutes/` | 生成的路由注册与逐接口适配 | 生成，不入库 |
| `packages/sdk-ts/` | `@agentflow/api`：手写运行时 + 生成的类型 / 方法 / 错误码 | 混合（见 §2.4） |
| `lingting-agent-flow-ui/src/lib/api-client.ts` | 唯一 SDK 实例与长耗时调用选项 | 手写，入库 |
| `tests/unit/apigen/` | 生成器与 DSL 的 Case | 手写，入库 |

依赖方向（无环）：`cmd/agentflow-gen → internal/apigen → apikit`；`internal/httpapi → apikit`；
`apiroutes → apikit + httpapi`；`internal/httpserver → apiroutes + httpapi`。`apikit` 不引用 `internal/*`。

---

## 4. 核心流程

```text
新增 / 修改接口
→ 在类型化 Handler 上写签名 + `@api METHOD PATH`
→ make gen（扫描源码 → IR → 两个 Builder）
→ go build / tsc 使用新产物
→ make gen-check（源码与产物一致）
→ 前端只改调用代码，不新增类型与路径
```

运行期：`ServeMux` → `apikit.Register` 的逐路由适配（依赖可用性 → 方法判定 → Path / Query / Body 解析）
→ Handler → 成功响应标记或错误 → 统一写出（JSON / 错误表 / SSE）。

---

## 5. 最终验收依据

| 项 | 命令 | 结论 |
|---|---|---|
| 类型化 Handler 全覆盖 | `grep -c '^// @api ' internal/httpapi/*.go` | 87 条，与生成清单的 87 条路由一致 |
| 无原始 HTTP 输入 | 检索 `ResponseWriter` / `*http.Request` / `r.URL.Query()` / `r.PathValue()` | `internal/httpapi` 内 0 命中 |
| 手写路由表已删除 | `wc -l internal/httpapi/routes.go` | 只剩参数名与动态段常量，无路由项 |
| 前端手写定义已删除 | `ls lingting-agent-flow-ui/src/lib/api` | 目录不存在 |
| 生成确定性 | `make gen-check` | 通过（6 个文件一致） |
| 非测试门禁 | `make check` | 通过（`gofmt -l` 无输出、`go vet ./...`、`go build ./...`、`gen-check`） |
| 五类类别验收 | `make test-cases TEST_KIND=...` | `unit` / `local` / `e2e` / `frontend` / `selfcheck` 通过 |
| 前端门禁 | `pnpm check` / `pnpm build` / `check-frontend-clean.sh` / `make web-verify` | 通过 |
| 一次完整 CI | push 后 `ci.yml` | **未运行**（见 §7） |

---

## 6. 行为变更与已接受的取舍

### 6.1 对外行为变更（已登记，均为裁决结果）

| 变更 | 内容 | 依据 |
|---|---|---|
| 依赖判定先于方法判定 | 全部路由的"依赖缺失 503"先于"方法不支持 405"；此前 33 条路由是先 405 | D6 |
| 405 文案归一 | 由方法集合统一推导（`、` 分隔、末项用「与」）；`Allow` 取值不变，流式路径不追加 `HEAD` | D6 |
| 请求体大小上限移除 | 原 7 档上限（4K / 16K / 32K / 64K / 8M）与 `http.MaxBytesReader` 全部删除；严格 JSON、单对象、未知字段 400、可选空体语义保留 | D2 |
| 内部错误隐藏 | 未命中错误表的错误统一为 500 + `服务内部错误`，完整信息只写日志；日志文案统一为「接口处理失败」，字段统一为 `error` | D7 |
| `verify-code-save` 错误分类 | 原实现一律 412，现按全局表分类：参数错误 400、记录或容器不存在 404、前置条件缺失 412、其余 500 隐藏 | 全局表 |
| 环境段值校验与方法的顺序 | 「非法环境类型 + 不支持的方法」由 400 变为 405；合法方法下结果不变 | D6 延伸 |
| 非法标识 404 的位置 | 仍先于 405，但判定从处理器内部前移到路由层 | 生成运行时 |
| 非整数查询参数文案 | 「分页参数 size 必须是大于 0 的整数」→「查询参数 size 必须是整数」；状态码与错误码不变 | 适配层 |
| 前端请求体零值 | 原先被删除的可选字段现在以零值出现在 JSON 里；服务端字段都是非指针类型，解码结果一致 | p9 |

### 6.2 已接受的取舍

| 取舍 | 结论 | 理由 |
|---|---|---|
| 生成产物入库 | 不入库 | 不存在"源码已改、生成未更新"的静默状态；门禁改为生成确定性 + `gen-check` |
| `Header[T]` / `Cookie[T]` | `Header[T]` 运行时已接入（无使用者）；`Cookie[T]` 只有类型契约与生成期校验 | 当前没有接口使用；`Cookie` 参数会让生成失败，接入随第一个使用者一起实现 |
| `ApiErrorCode` 类型 | 保留但无调用方 | 它是取值集合的表达；把 `ApiError.code` 收窄会让未知错误码变成类型错误 |
| 错误码全集 | 从 `apikit` 的 `Code*` 常量提取，不从错误表反推 | 兜底 404 / 405 与 `OutcomeError` 的结论码不经过错误表 |
| 请求体策略 | 全部由标记类型承载，DSL 只写 Method / Path | 与"签名即契约"一致；代价是大小上限这类横切策略无处表达，因此按 D2 直接移除 |
| 生成器用例读真实源码 | 期望值随源码同步 | 验证的是"当前源码能被正确扫描"，不是脱离源码的模拟数据 |

---

## 7. 遗留事项

1. **`real` 类别（32 条）从未执行**：真实 SSH、远程 Docker、容器内真实 Pi 需要真实设备与
   `AGENTFLOW_REAL_TESTS_GRANTED` 授权。V5 的改动面在 `internal/httpapi`、`packages/**` 与前端，
   `integration-remote-*` 通过 HTTP 与 CLI 间接覆盖同一批接口，因此这仍是当前最大的未验证面。
2. **一次完整 CI 尚未运行**：12 个 V5 提交（`333e3c2`–`f4e46c1`）仍只在本地验证，未推送；
   `go-static` 的 `gen-check`、`go-inventory` 的分组核验、`ui-gates` 与 `real-tests` 的 Job 依赖
   需要在 GitHub Actions 上确认。
3. **本机跳过项掩盖平台相关缺陷**：`unit` 的 7 条符号链接用例与 `selfcheck` 的 2 条 Unix 进程树用例
   在本机永远跳过，只在 CI 的 `ubuntu-latest` 上执行。
4. **~~`docs/http-api.md` 与 `gen.manifest` 没有自动比对~~**：V6 p3 已删除 `docs/http-api.md`，接口契约的唯一
   来源收敛为 Go Handler 签名与 `@api` 注释，不再维护第二份接口清单，因此不需要比对门禁。
5. **~~`tests/unit/apigen` 未覆盖错误码提取方向~~**：V6 p3 已在生成器内补齐守点——
   `checkErrorCodeProperties` 拦截 TS 属性名折叠（`CodeFooBar` 与 `CodeFoobar` 都映射为 `fooBar`），
   `missingErrorCodes` 按产物内容回读「声明的常量必须都进入 SDK」。两项都会让 `make gen` / `gen-check` 失败。
6. **`.github/scripts/` 仍无契约测试**：解释器调用、参数与退出码只能人工核对（沿用 V3 / V4 的结论）。
7. **数据库 Schema 审计没有自动化守点**：迁移脚本只能人工核对（见 `AGENTS.md` 的数据库约束规范）。

---

## 8. 收口记录（2026-12-02）

- 阶段文档 `.steps/v5/**`（版本 `README.md` 与 s0 的 `p0`–`p17`、`p1_决策1.md`）在本文定稿后删除；本文是
  V5 的唯一终态来源。
- 代码注释中指向阶段文档的位置改为指向本文：`go.mod` 的依赖准入、`packages/sdk-go/apikit/ir.go` 的 IR
  分组与类型映射约束、`tests/unit/apigen/*` 的用例落点与错误表顺序、`tests/unit/httpapi/cases_environments.go`
  的 503 / 405 顺序。
- `README.md` 的 `.steps/` 索引与 `docs/workspace.md` 的目录说明登记 V5 终态。
- 收口动作本身未改任何业务代码、未改测试用例意图、未运行测试；§5 的门禁结论来自本次收口前的
  `make check` 与 §2.7 登记的五次类别运行产物。

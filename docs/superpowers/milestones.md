# AURA Crystal 开发里程碑总览

> 本文面向项目负责人，用于查看产品能力、开发进度和下一步。详细的执行约束、提交锚点与机器证据见 `docs/superpowers/agent-execution-manifest.yaml` 和 `docs/superpowers/execution-units.yaml`。

## 一览

| 项目 | 当前状态 |
|---|---|
| 总进度 | 16 / 33 个 execution unit 已完成；M4 非支付代码验证完成，M5 U022/U022A/U023/U024 与 M6 U025/U026 非支付能力已验证 |
| 当前里程碑 | M7：非支付交付门禁已验证，正式外部验收待资源 |
| 当前工作 | U030 非支付行为测试、YAML 门禁和 ThinkPad 审计测试已通过；U028 隔离备份恢复与审计保留已验证；正式 manifest replay 在历史 U005 Compose 依赖下载处受网络阻断，支付/provider/真机/外部通知/独立 reviewer 仍未执行 |
| 最近通过门禁 | ThinkPad 整仓 Go 测试、M5 SQL 专项、Race 和 Vet 通过 |
| 需要负责人介入 | 暂无。U003、U026 到期时需要原生设备与外部 provider 凭据 |

## 里程碑路线图

| 里程碑 | 你将获得的能力 | 对应 unit | 状态 |
|---|---|---|---|
| M1：项目可运行基础 | 可启动 API、健康检查、隔离数据库、统一错误响应 | U001、U002、U004、U005、U006 | 已完成 |
| M2：用户、数据库与认证 | 用户数据、角色、JWT 登录和权限控制 | U007、U008、U009、U008A、U010、U011、U012 | 已完成 |
| M3：商品设计、报价与购物车 | 商品选择、设计保存、报价快照、购物车 | U013、U014、U015、U016 | 已完成 |
| M4：下单、库存、支付与退款 | 库存预占、下单、支付 Webhook、订单、退款和履约 | U017、U017A、U018、U019、U020、U021 | 非支付路径已验证；真实支付待外部联调 |
| M5：通知、存储、Worker 与后台 | 上传、Push、邮件、异步任务、管理后台与审计 | U022、U022A、U023、U024 | U022/U022A/U023/U024 非支付能力已验证，形式化 reviewer 仍待补齐 |
| M6：移动端与 Web 联调 | 原生登录、设备证明、移动端支付、Web 商城流程 | U003、U025、U026、U027 | U025/U026/U027 非支付路径已验证；U003 待推进，U026/U027 外部验收待资源 |
| M7：生产验收与交付 | 生产 Compose、备份恢复、监控、CI、Runbook、发布门禁 | U028、U029、U030 | U028/U029 非支付门禁已验证，U028 隔离备份恢复与审计保留已通过；U030 行为门禁已通过，历史 Compose replay、外部通知/告警、实际 CI runner 和正式 reviewer 仍受外部条件阻断 |

## 当前里程碑：M6 移动端与 Web 联调

### 当前完成后你可以做什么

- 使用受约束的图片上传并校验对象元数据。
- 绑定物理设备 Push token，记录投递回执和设备确认。
- 由 Outbox Worker 可靠投递通知，并在后台完成审计和订单操作。
- 在移动端没有真实 provider 配置时，明确看到配置状态；配置后可登录并保存设计。

### 当前进度

- U022 事务型 Outbox 已通过真实 PostgreSQL 生命周期测试。
- U022A 上传、Push token、原生验收、登录/流程回执和 Push delivery 已通过 ThinkPad SQL 联调。
- 所有 M5 写入接口已补事务幂等；ThinkPad `go test ./... -count=1`、Race 和 Vet 均通过。
- U024 管理后台后端已接入角色变更、审计列表、订单状态、商品价格和 US 运费原子操作；前端已提供五个可渲染运营页面。
- U025/U026 移动端已接入 Clerk 状态桥、设计保存、attestation、购物袋、原生订单、Push token 和支付未配置阻断；Web export 与原生验证脚本通过。
- U027 Web 已接入共享 API 客户端和商业流程控制器；本地 mock server 行为测试、Web build、渲染测试、lint 与 ThinkPad 后端整仓回归通过。
- U028 production Compose 已在 ThinkPad 以独立 project/volume 启动：迁移、API、Worker、PostgreSQL、Caddy healthy，readiness 通过且公网入口不暴露 metrics。
- U028 备份脚本已修复 SHA-256 sidecar 指向临时路径的问题；ThinkPad 临时 PostgreSQL + age fixture 已完成加密备份、恢复和 90 天审计保留验证。
- U029 已加入 CI workflow、Runbook validator、授权审计和 integration 入口；本地契约门禁与 ThinkPad 授权审计/集成测试通过。
- 真实 R2、Expo Push、Apple App Attest 和 Google Play Integrity 未执行；形式化 completion attestation 仍保持待独立 reviewer。

### 接下来顺序

1. 继续推进 U026/U027：补真机 attestation、Push ticket/receipt、EAS build、Web 认证桥和 provider 登录矩阵；支付在线链路保持外部阻断。
2. 具备真实 provider 与真机后，补 R2、Expo、App Attest、Play Integrity 和支付在线验收。
3. 继续执行 U030 清单 validator 与最终证据汇总；实际 CI runner、生产备份目标、部署/回滚和 provider/真机资源仍需外部验收后，再补齐全部形式化 completion attestation。

### 已交付能力

- 上传 MIME、大小和 SHA-256 约束，完成时校验对象元数据和用户所有权。
- Push token 按用户、物理设备、平台和 build 绑定，支持安全轮换。
- 原生验收 challenge、单次 token、登录探针、流程回执和 Push delivery 设备确认。
- 上传、Push token、原生验收和投递确认均支持数据库事务幂等。
- Worker 支持有界重试、指数退避、死信，并和订单过期、退款 reconciliation 共享进程取消上下文。

## 已完成能力：M1 项目可运行基础

### 已交付

- Expo 移动端基础标识与 provider 清单。
- Go API、`GET /healthz` 与请求 ID。
- Docker Compose 中的 API 与 PostgreSQL 健康检查。
- Docker 构建上下文隔离，避免本地敏感文件和依赖产物进入镜像。
- 404 / 405 JSON `ErrorEnvelope`，包括 UUIDv7 `request_id` 与 405 的 `Allow` 响应头。

### 最近验证

ThinkPad 隔离验证环境已通过：

```text
manifest valid: 9 tasks
execution units valid: 33 units
```

验证会重放 U005、U006 的 Red / reviewer / Green 命令，并校验提交链、机器结果、证据、作者身份与文件白名单。

## 已完成能力：M2 用户、数据库与认证

### 已交付

- 身份数据库 migration（users / roles / audit，UUIDv7 与唯一约束）。
- sqlc 查询与事务回滚 helper。
- 完整 schema 约束 migration（catalog / checkout / assets / notifications）。
- admin / 运费 / 目录的幂等 bootstrap 命令。
- OpenAPI 契约、固定版本生成的共享 TypeScript client 与 Prism mock 回放。
- RS256 JWT 验证与首次登录本地用户原子 upsert。
- customer < operator < admin 角色层级权限校验。

### 最近验证

ThinkPad 隔离验证环境已通过全清单门禁：

```text
manifest valid: 9 tasks
execution units valid: 33 units
```

重放 T00–T03 全部 complete 单元的 Red / reviewer / Green（含 postgres、docker compose、openapi-generator v7.12.0、Prism 5.12.0、并发 JWT 首登），并校验提交链、机器结果、证据、作者身份与文件白名单。

## 外部资源与预计阻塞

| Unit | 资源 | 何时需要 | 当前状态 |
|---|---|---|---|
| U003 | iOS / Android provider 登录探针、测试账号或设备 | M6 开始时 | 尚未请求 |
| U026 | 原生真机、App Attest / Play Integrity、支付与 Push 在线验证资源 | M6 中后期 | 尚未请求 |

没有资源时，相关 unit 将标记为 `blocked_external`，并记录需要提供的内容；不会伪造完成状态。

## 更新规则

- 每完成或阻塞一个 unit，同步更新本文件的总进度、所属里程碑、当前工作和下一步。
- 每次汇报默认先给「一览」和「当前里程碑」，技术门禁细节仅在需要时展开。
- 本文件是管理视图；机器可验证的唯一事实来源仍是 execution manifest 与 execution units 台账。

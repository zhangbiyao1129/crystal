# AURA Crystal 开发里程碑总览

> 本文面向项目负责人，用于查看产品能力、开发进度和下一步。详细的执行约束、提交锚点与机器证据见 `docs/superpowers/agent-execution-manifest.yaml` 和 `docs/superpowers/execution-units.yaml`。

## 一览

| 项目 | 当前状态 |
|---|---|
| 总进度 | 16 / 33 个 execution unit 已完成；M4 非支付代码验证完成 |
| 当前里程碑 | M4：非支付路径已收口，真实支付待外部联调 |
| 当前工作 | 保留支付供应商边界，准备进入 M5；形式化 U017-U021 completion attestation 仍待独立 reviewer 提交链 |
| 最近通过门禁 | M1-M3 API 联调、M4 SQL 专项、M4 定向单元、Race、Vet 和 ThinkPad 整仓 Go 测试通过 |
| 需要负责人介入 | 暂无。U003、U026 到期时需要原生设备与外部 provider 凭据 |

## 里程碑路线图

| 里程碑 | 你将获得的能力 | 对应 unit | 状态 |
|---|---|---|---|
| M1：项目可运行基础 | 可启动 API、健康检查、隔离数据库、统一错误响应 | U001、U002、U004、U005、U006 | 已完成 |
| M2：用户、数据库与认证 | 用户数据、角色、JWT 登录和权限控制 | U007、U008、U009、U008A、U010、U011、U012 | 已完成 |
| M3：商品设计、报价与购物车 | 商品选择、设计保存、报价快照、购物车 | U013、U014、U015、U016 | 已完成 |
| M4：下单、库存、支付与退款 | 库存预占、下单、支付 Webhook、订单、退款和履约 | U017、U017A、U018、U019、U020、U021 | 非支付路径已验证；真实支付待外部联调 |
| M5：通知、存储、Worker 与后台 | 上传、Push、邮件、异步任务、管理后台与审计 | U022、U022A、U023、U024 | 未开始 |
| M6：移动端与 Web 联调 | 原生登录、设备证明、移动端支付、Web 商城流程 | U003、U025、U026、U027 | 未开始；部分依赖外部资源 |
| M7：生产验收与交付 | 生产 Compose、备份恢复、监控、CI、Runbook、发布门禁 | U028、U029、U030 | 未开始 |

## 当前里程碑：M4 下单、库存、支付与退款

### 完成后你可以做什么

- 浏览可选商品并保存自定义设计。
- 生成带快照的报价，加入购物车结算。

### 当前进度

- M4 SQL checkout、库存过期、原生证明、Webhook、履约和退款路径已在 ThinkPad 隔离 PostgreSQL 上通过。
- M4 定向测试、Race、Vet 和 `go test ./... -count=1` 均通过。
- 真实 Stripe、PaymentSheet、App Attest/Play Integrity 未执行；execution ledger 的形式化 completion attestation 仍保持真实状态。

### 接下来顺序

1. 进入 M5：通知、存储、Worker 与后台能力。
2. 具备真实支付账号和 Webhook 后，执行 Stripe PaymentIntent、Tax、退款和 PaymentSheet 在线验收。
3. 有独立 reviewer 提交链后，再补齐 U017-U021 的形式化 Red、Green、completion attestation。

### 已交付能力

- `GET /stones` 只返回活动商品，报价前拒绝停用商品。
- 设计支持 1–3 个唯一位置、珠子数量 1–60，并按用户归属保存、读取和更新。
- 设计报价按当前活动 USD 价格计算整数美分 subtotal，持久化不可变 `item_snapshot`。
- 购物袋按用户唯一，支持 1–10 个不重复 design quote 的原子替换，并拒绝跨用户或过期报价。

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

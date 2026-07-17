# AURA Crystal 开发里程碑总览

> 本文面向项目负责人，用于查看产品能力、开发进度和下一步。详细的执行约束、提交锚点与机器证据见 `docs/superpowers/agent-execution-manifest.yaml` 和 `docs/superpowers/execution-units.yaml`。

## 一览

| 项目 | 当前状态 |
|---|---|
| 总进度 | 6 / 33 个 execution unit 已完成 |
| 当前里程碑 | M2：用户、数据库与认证 |
| 当前工作 | U008：sqlc 查询与事务回滚 |
| 最近通过门禁 | ThinkPad 上的 manifest validator：`EXIT=0`，33 个 unit 台账校验通过 |
| 需要负责人介入 | 暂无。U003、U026 到期时需要原生设备与外部 provider 凭据 |

## 里程碑路线图

| 里程碑 | 你将获得的能力 | 对应 unit | 状态 |
|---|---|---|---|
| M1：项目可运行基础 | 可启动 API、健康检查、隔离数据库、统一错误响应 | U001、U002、U004、U005、U006 | 已完成 |
| M2：用户、数据库与认证 | 用户数据、角色、JWT 登录和权限控制 | U007、U008、U009、U008A、U010、U011、U012 | 进行中（1 / 7） |
| M3：商品设计、报价与购物车 | 商品选择、设计保存、报价快照、购物车 | U013、U014、U015、U016 | 未开始 |
| M4：下单、库存、支付与退款 | 库存预占、下单、支付 Webhook、订单、退款和履约 | U017、U017A、U018、U019、U020、U021 | 未开始 |
| M5：通知、存储、Worker 与后台 | 上传、Push、邮件、异步任务、管理后台与审计 | U022、U022A、U023、U024 | 未开始 |
| M6：移动端与 Web 联调 | 原生登录、设备证明、移动端支付、Web 商城流程 | U003、U025、U026、U027 | 未开始；部分依赖外部资源 |
| M7：生产验收与交付 | 生产 Compose、备份恢复、监控、CI、Runbook、发布门禁 | U028、U029、U030 | 未开始 |

## 当前里程碑：M2 用户、数据库与认证

### 完成后你可以做什么

- 保存用户、角色和审计记录。
- 通过 JWT 登录并自动创建本地用户。
- 区分 customer 与 admin 权限。
- 让后续商品、订单和后台能力基于真实数据库与统一 API 契约开发。

### 当前进度

- 已完成：1 / 7 个 unit（U007）。
- 下一项：**U008**。
- U007 已完成：首个 PostgreSQL migration 已建立 users、角色与 audit_logs；重复 `clerk_user_id` 会被唯一约束拒绝。
- U008 完成条件：sqlc 查询与事务 helper 能确保失败回滚不遗留用户数据。

### 接下来顺序

1. ✅ U007：users / roles / audit migration。
2. U008：sqlc 查询与事务回滚。
3. U009：商品、结算、资源与通知数据库约束。
4. U008A：管理员、运费与初始商品 bootstrap。
5. U010：OpenAPI 生成与 mock 回放。
6. U011：JWT 验证与首次登录用户 upsert。
7. U012：角色权限控制。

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

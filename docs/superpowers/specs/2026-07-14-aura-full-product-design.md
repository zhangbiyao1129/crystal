# AURA 全量产品规格

## 目标

交付可上线的 AURA 水晶定制产品：现有 Web 前端、iOS/Android App、Go 后端、订单支付、运营管理、通知、容器化部署与恢复演练。目标不是演示页面，而是让真实用户完成“登录、定制、付款、查询订单、收货”的闭环。

## 用户与范围

- 顾客：使用 Apple、Google 或邮箱验证码登录；浏览水晶、保存设计、下单、付款、查看订单。
- 运营人员：维护水晶、价格、库存、订单状态；所有修改可追溯。
- 管理员：管理运营人员权限、退款与审计记录。
- 美国境内实体商品：金额以 USD 美分整数保存；Stripe 处理支付和销售税；不保存银行卡资料。

不包含：推荐算法、聊天、积分、订阅、跨境税务引擎、微服务平台、自建 OAuth 服务。

## 已确定技术决策

| 领域 | 决策 |
|---|---|
| 客户端 | Expo React Native（iOS/Android）与保留现有 vinext Web |
| API | Go、chi、OpenAPI 3.1、Zod 不参与后端校验；Go 负责所有可信业务规则 |
| 数据 | PostgreSQL、pgx、sqlc、goose 迁移 |
| 身份 | Clerk；API 用 JWKS 验证 access token，并在本地 `users` 表映射 `clerk_user_id` |
| 支付与税费 | Stripe PaymentSheet、Stripe Tax、Stripe Webhook |
| 文件 | R2 私有桶、后端签发上传 URL |
| 异步 | PostgreSQL transactional outbox；同一 Go 镜像的 `worker` 命令消费任务 |
| 通知 | Resend 邮件、Expo Push |
| 部署 | Docker Compose：Caddy、api、worker、postgres；生产数据库不对公网开放 |

## 运行结构

```text
Web / Expo App
      │ HTTPS + Bearer Token
      ▼
Caddy ──► Go API ──► PostgreSQL
                 ├─► Clerk / Stripe / R2
                 └─► outbox_jobs ◄── Go Worker ──► Resend / Expo Push
```

API 是唯一写入业务数据的入口。Worker 不接收公网请求；只读取已提交的 outbox 任务。支付平台、登录平台、图片存储与邮件均通过小型 provider 接口隔离，业务模块不直接依赖第三方 SDK。

## 领域模型与不可变规则

### 身份与权限

- `users` 按 `clerk_user_id` 唯一；首次已验证请求自动创建本地用户。
- `roles` 仅为 `customer`、`operator`、`admin`；管理员接口逐条做角色检查。
- 外部公开 ID 为 UUIDv7；内部关联可使用 bigint。

### 商品、设计与报价

- `stones` 保存可售状态、展示资料和库存策略；`stone_prices` 保存金额与币种。
- `designs` 属于用户，`design_items` 最多三种水晶；草稿可编辑。
- `quotes` 是不可变快照：服务端基于设计、珠径、手围和当时价格计算；客户端金额永不可信。

### 订单、库存与支付

- `orders` 保存设计和商品的成交快照，禁止通过后续改价影响历史订单。
- 状态为 `pending_payment`、`paid`、`in_production`、`shipped`、`delivered`、`cancelled`、`refunded`。
- 创建 PaymentIntent 时，在事务内建立库存预占；`payment_intent.payment_failed` 保留预占以允许同一 PaymentIntent 换支付方式重试，只有预占失效或 PaymentIntent 取消时释放；Webhook 付款成功时正式扣减。
- `webhook_events.provider_event_id` 唯一；任何 Stripe 事件重复送达只处理一次。
- 所有用户发起的写请求均有按 (user_id, route, idempotency_key) 作用域的安全重放与审计记录；Stripe webhook 以 provider event ID 幂等。
- `shipping_addresses` 是订单创建时的不可变地址快照；下单前由 Stripe Tax 按美国目的地计算税额并写入订单。
- `shipping_rates` 保存运营人员维护的美国境内有效运费；创建订单时把运费写入不可变订单快照，客户端不能自行传入运费。
- `shipments` 保存运营人员录入的承运商、追踪号和发货时间；首版不接第三方物流 API，但订单页必须展示这些资料。
- 退款时由管理员选择“恢复库存”或“不恢复库存”，该选择与原因写入审计日志。

### 通知与数据保护

- `outbox_jobs` 与订单变更同事务写入；Worker 使用 `FOR UPDATE SKIP LOCKED` 领取任务并指数退避重试。
- 地址与电话仅用于履约，最小化返回；日志不得记录 token、支付凭证或完整地址。
- R2 上传 URL 限制对象键、MIME 类型、大小和用户归属。

## API 契约

`api/openapi.yaml` 为唯一真相；生成共享的 Web/Expo TypeScript client 和接口测试夹具，目录固定为 `apps/src/api/generated`。

| API 组 | 示例 |
|---|---|
| 身份 | `GET /v1/me` |
| 商品 | `GET /v1/stones` |
| 设计 | `POST /v1/designs`、`POST /v1/designs/{id}/quotes` |
| 购物袋 | `GET/PUT /v1/cart` |
| 支付与订单 | `POST /v1/checkout/payment-intent`、`GET /v1/orders`、`GET /v1/orders/{id}` |
| 地址与履约 | `PUT /v1/checkout/shipping-address`、`POST /v1/checkout/quote`、`POST /v1/admin/orders/{id}/shipments` |
| 文件与通知 | `POST /v1/uploads/presign`、`POST /v1/devices/push-tokens` |
| Webhook | `POST /v1/webhooks/stripe` |
| 管理 | `/v1/admin/stones`、`/v1/admin/orders/{id}/status`、`/v1/admin/users`、`/v1/admin/audit-logs`、`/v1/admin/refunds` |

每个错误统一返回 `code`、`message`、`request_id`；列表接口使用不透明 cursor；所有写请求接受 `Idempotency-Key`。

## 交付与验收

完成定义：

1. iOS 真机完成 Apple 与 Google 登录，Android 真机完成 Google 登录；Email 验证码至少在任一平台完成；iOS 与 Android 均完成保存设计、购物袋、Stripe 测试付款、订单查询和 Push 收件确认。
2. Stripe CLI 或测试回放验证成功、失败、重复、乱序 Webhook；订单和库存均正确。
3. Docker Compose 在干净机器完成迁移、健康检查、API 冒烟测试；Caddy 只暴露 80/443。
4. 每日备份上传至 R2/S3，并在空 PostgreSQL 实例实际恢复通过。
5. 运营人员可管理商品、库存、订单状态；敏感操作有审计记录。
6. 美国目的地的 Stripe Tax calculation/transaction、运费、收货地址和追踪号在订单快照与顾客订单页一致。
7. JSON 日志、readiness、内部 metrics、Webhook/outbox/provider/备份告警和故障注入按 `observability.md` 验收通过。
8. iOS 与 Android 使用 development/preview 原生构建完成 `eas-and-native-acceptance.md` 的双端矩阵；BLOCKED 不得通过 release gate。

## 外部前置条件

实际发布前必须由项目所有者提供：Apple Developer、Google Play、Clerk、Stripe、Resend、R2/S3 账户与各自的非生产/生产凭据。凭据只放部署环境，不进入 Git、日志或文档。

## AI 自驱执行契约

本规格、同日期计划、`docs/superpowers/agent-execution-manifest.yaml`、`execution-units.yaml`、工具链、数据字典、OpenAPI、SQL schema contract、支付状态机、界面验收、部署前置、evidence 模板与 manifest 校验脚本一起构成唯一执行输入。AI 必须按 unit 依赖顺序执行，禁止根据“看起来合理”擅自增加产品能力、修改已冻结决策或跳过证据。

### 冻结决策

- 后端语言为 Go；数据库为 PostgreSQL；容器编排为 Docker Compose。
- App 为 Expo React Native；现有 vinext 页面保留且只通过 OpenAPI client 接入业务 API。
- 登录、支付、邮件、文件存储分别使用 Clerk、Stripe、Resend、R2；不得替换或自建等价服务，除非用户更新本规格。
- 税费使用 Stripe Tax；履约由运营人员录入承运商与追踪号；不得在未更新规格时自行接入物流聚合服务。
- 单体模块化 API 与同镜像 Worker 是唯一初始服务边界；不得新增 Redis、消息队列、微服务或第二数据库。

### 每个任务的强制循环

1. 读取当前 execution unit 的前置 unit 证据、文件白名单、失败测试、绿测和目标文件；工作区不干净或基线测试失败时停止。
2. 先新增最小失败测试并运行，保存失败命令与输出摘要。
3. 只实现使该测试通过的最小代码；运行任务指定的精确验证命令。
4. 运行静态检查与全量相关测试；检查 diff 只包含当前任务文件。
5. 将命令、退出码、测试数量、关键断言写入 `docs/evidence/<unit-id>.md`，逐一勾选该 unit 的 evidence 名称；执行器同时生成 `docs/evidence/results/<unit-id>.json`，记录固定 Green 命令、SHA-256、零退出码和 UTC 时间，校验器会重放该命令。
6. 提交实现和 Green 证据，记录 `implementation_commit`。独立复核通过后，先提交完整 evidence；随后在 unit 中记录该提交的 `evidence_commit`，并用下一个 completion commit 提交 `status=complete` 和状态台账。validator 必须检查 completion commit 的父提交就是 `evidence_commit`，并检查从 `active_from_commit` 到 completion commit 的完整范围。阶段状态只能在其全部 units complete、且汇总证据 `docs/evidence/<Txx>.md` 勾选 manifest 的 `required_evidence` 后更新为 `complete`。

manifest 与 execution unit 中的 `status` 只能是 `planned`、`active`、`blocked_external`、`complete`。执行者开始 unit 时将它改为 `active`；只有所有 evidence 对应证据存在并通过独立复核时才能改为 `complete`。`blocked_external` 必须附带 `blocker`、`needed_from_user` 和 `offline_work_remaining`。validator 必须在每次状态变化、合并和 release 前运行；`--release` 仅在所有阶段、所有 unit 和 release evidence 均 complete 后通过。

开始 unit 的提交必须记录 `active_from_commit`（开始前的 HEAD SHA）。实现和 Green 先在 status=active 时提交，并记录 `implementation_commit`；独立复核通过后，再提交 evidence、机器 Green 结果、status=complete 和 `completion_commit`。validator 对 active unit 比对从 active_from_commit 到工作区的文件范围；对 complete unit 比对从 active_from_commit 到 completion_commit 的完整范围。两种范围都只能含 unit files 白名单、状态台账、该 unit/阶段 evidence 和该 unit 的机器结果。

U003 的真实设备登录证据必须遵循 `eas-and-native-acceptance.md` 的 provider 矩阵：iOS Apple、iOS Google、Android Google，以及任一平台 Email，共 4 条 PASS 行；每条都必须含设备非敏感标识、build ID 和 development/preview channel。只有这些原生构建证据有效；任何 BLOCKED 结果都必须把 U003 标记为 `blocked_external`，不能标记 complete 或满足 release gate。U026 还必须通过专用原生流程校验：EAS 只验证双端 build ID 的平台、完成状态与 development/preview 属性；服务端在创建 PaymentIntent 时保存原生请求头的 build/platform，并在订单查询时以同一请求头和订单事实验证双端 PaymentSheet、订单刷新、订单公开 ID 和 Push 登记，不能用登录证据替代。

### 阻断与升级

- 连续三次相同命令失败时，停止重试，记录根因、已验证事实、下一步最小实验。
- 缺少外部账号、OAuth 回调域名、真实支付密钥、Apple/Google 开发者签名或服务器访问权时，标记 `blocked_external`；继续可离线验证的任务，但不得伪造真实联调成功。
- 未经用户明确授权，AI 不推送、不开 MR、不部署、不发布 App、不使用生产凭据、不执行退款。

### 最终交付包

最终交付必须包含：可复现的 Compose 环境、所有迁移、OpenAPI 文件与生成脚本、测试夹具、每项任务证据、部署/回滚/恢复 Runbook、已知外部阻断清单。只有 manifest 的 `release-gate` 全部通过，才允许声明“工程化产品已交付”。

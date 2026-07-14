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
- 创建 PaymentIntent 时，在事务内建立库存预占；预占在失效、付款失败或取消时释放；Webhook 付款成功时正式扣减。
- `webhook_events.provider_event_id` 唯一；任何 Stripe 事件重复送达只处理一次。
- 所有创建支付、退款和订单状态修改均有 idempotency key 与审计记录。
- `shipping_addresses` 是订单创建时的不可变地址快照；下单前由 Stripe Tax 按美国目的地计算税额并写入订单。
- `shipping_rates` 保存运营人员维护的美国境内有效运费；创建订单时把运费写入不可变订单快照，客户端不能自行传入运费。
- `shipments` 保存运营人员录入的承运商、追踪号和发货时间；首版不接第三方物流 API，但订单页必须展示这些资料。
- 退款时由管理员选择“恢复库存”或“不恢复库存”，该选择与原因写入审计日志。

### 通知与数据保护

- `outbox_jobs` 与订单变更同事务写入；Worker 使用 `FOR UPDATE SKIP LOCKED` 领取任务并指数退避重试。
- 地址与电话仅用于履约，最小化返回；日志不得记录 token、支付凭证或完整地址。
- R2 上传 URL 限制对象键、MIME 类型、大小和用户归属。

## API 契约

`api/openapi.yaml` 为唯一真相；生成 Go handler 接口、Expo/Web TypeScript 客户端和接口测试夹具。

| API 组 | 示例 |
|---|---|
| 身份 | `GET /v1/me` |
| 商品 | `GET /v1/stones`、`GET /v1/products` |
| 设计 | `POST /v1/designs`、`POST /v1/designs/{id}/quotes` |
| 购物袋 | `GET/PUT /v1/cart` |
| 支付与订单 | `POST /v1/checkout/payment-intent`、`GET /v1/orders/{id}` |
| 地址与履约 | `PUT /v1/checkout/shipping-address`、`GET /v1/checkout/quote`、`POST /v1/admin/orders/{id}/shipments` |
| Webhook | `POST /v1/webhooks/stripe` |
| 管理 | `/v1/admin/stones`、`/v1/admin/orders`、`/v1/admin/refunds` |

每个错误统一返回 `code`、`message`、`request_id`；列表接口使用不透明 cursor；所有写请求接受 `Idempotency-Key`。

## 交付与验收

完成定义：

1. iOS 与 Android 真机均完成 Apple/Google 登录、保存设计、购物袋、Stripe 测试付款、订单查询。
2. Stripe CLI 或测试回放验证成功、失败、重复、乱序 Webhook；订单和库存均正确。
3. Docker Compose 在干净机器完成迁移、健康检查、API 冒烟测试；Caddy 只暴露 80/443。
4. 每日备份上传至 R2/S3，并在空 PostgreSQL 实例实际恢复通过。
5. 运营人员可管理商品、库存、订单状态；敏感操作有审计记录。
6. 美国目的地的税额、运费、收货地址和追踪号在订单快照与顾客订单页一致。

## 外部前置条件

实际发布前必须由项目所有者提供：Apple Developer、Google Play、Clerk、Stripe、Resend、R2/S3 账户与各自的非生产/生产凭据。凭据只放部署环境，不进入 Git、日志或文档。

## AI 自驱执行契约

本规格、同日期计划、`docs/superpowers/agent-execution-manifest.yaml`、工具链、数据字典、API 契约、evidence 模板与 manifest 校验脚本一起构成唯一执行输入。AI 必须按 manifest 的顺序执行，禁止根据“看起来合理”擅自增加产品能力、修改已冻结决策或跳过证据。

### 冻结决策

- 后端语言为 Go；数据库为 PostgreSQL；容器编排为 Docker Compose。
- App 为 Expo React Native；现有 vinext 页面保留且只通过 OpenAPI client 接入业务 API。
- 登录、支付、邮件、文件存储分别使用 Clerk、Stripe、Resend、R2；不得替换或自建等价服务，除非用户更新本规格。
- 税费使用 Stripe Tax；履约由运营人员录入承运商与追踪号；不得在未更新规格时自行接入物流聚合服务。
- 单体模块化 API 与同镜像 Worker 是唯一初始服务边界；不得新增 Redis、消息队列、微服务或第二数据库。

### 每个任务的强制循环

1. 读取 manifest 中当前任务的前置任务证据与目标文件；工作区不干净或基线测试失败时停止。
2. 先新增最小失败测试并运行，保存失败命令与输出摘要。
3. 只实现使该测试通过的最小代码；运行任务指定的精确验证命令。
4. 运行静态检查与全量相关测试；检查 diff 只包含当前任务文件。
5. 将命令、退出码、测试数量、关键断言写入 `docs/evidence/<task-id>.md`。
6. 提交当前任务文件和证据；独立复核通过后才把 manifest 中任务状态更新为 `complete`。

manifest 中每项任务的 `status` 只能是 `planned`、`active`、`blocked_external`、`complete`。执行者开始任务时将它改为 `active`；只有所有 `required_evidence` 对应证据存在并通过独立复核时才能改为 `complete`。`blocked_external` 必须附带 `blocker`、`needed_from_user` 和 `offline_work_remaining`。

### 阻断与升级

- 连续三次相同命令失败时，停止重试，记录根因、已验证事实、下一步最小实验。
- 缺少外部账号、OAuth 回调域名、真实支付密钥、Apple/Google 开发者签名或服务器访问权时，标记 `blocked_external`；继续可离线验证的任务，但不得伪造真实联调成功。
- 未经用户明确授权，AI 不推送、不开 MR、不部署、不发布 App、不使用生产凭据、不执行退款。

### 最终交付包

最终交付必须包含：可复现的 Compose 环境、所有迁移、OpenAPI 文件与生成脚本、测试夹具、每项任务证据、部署/回滚/恢复 Runbook、已知外部阻断清单。只有 manifest 的 `release-gate` 全部通过，才允许声明“工程化产品已交付”。

# AURA M4 订单、库存与支付边界设计

## 目标

在不依赖真实支付账号、Stripe 回调或原生设备证明的前提下，完成 M4 的后端业务实现：地址保存、checkout quote、订单创建、有限库存预占与释放、订单查询、支付 Webhook 状态机、过期 Worker、履约发货和退款边界。所有外部 provider 通过接口隔离，真实 provider 代码可以实现，但本轮只做离线/fake provider 验证，不宣称真实支付通过。

## 两轮方向结论

第一轮确认 U017、U017A、U018、U019、U020、U021 是 T05 的完整执行范围，当前代码只有 M1-M3，M4 领域包和 Worker 尚未创建。

第二轮确认 T02 已把 M4 所需表、枚举、索引和约束写入 `000003_checkout.sql`，因此 M4 不新增重复表；实现必须围绕现有 schema contract 和 `checkout-state-machine.md` 编写 SQL。当前 API 入口只装配 M3，M4 必须补充真实入口装配。

## 架构

### 订单与库存

`backend/internal/order` 负责地址、checkout quote、订单快照、库存预占、订单查询和过期释放。所有创建订单的动作使用一个数据库事务：

1. 锁定用户购物袋、来源 design quote 和地址。
2. 校验 checkout quote 的来源集合、购物袋哈希、地址快照和金额。
3. 创建 `pending_payment` 订单和不可变 `order_items`。
4. 对 `finite` 商品按固定顺序 `FOR UPDATE` 锁定 `inventory`，检查 `on_hand - reserved`，成功后增加 `reserved` 并写 active reservation。
5. 对 `unlimited` 商品不读取库存、不创建 reservation。
6. 创建 payment attempt 和必要的 outbox 记录。
7. 任意一步失败全部回滚。

预占生命周期固定为 30 分钟。`RunExpiryOnce` 只处理过期 active reservation，并将仍为 `pending_payment` 的订单改为 `cancelled`；支付失败保留预占，PaymentIntent 取消和过期才释放预占。

### Checkout、幂等与外部 provider

`checkout` 只依赖接口，不直接依赖 Stripe SDK：

- `TaxProvider` 负责创建或查询 Tax calculation。
- `PaymentIntentProvider` 负责创建或查询 PaymentIntent。
- `AttestationProvider` 负责验证 App Attest/Play Integrity proof。

本轮使用确定性的 fake provider 验证金额、快照、幂等键和失败回滚；Stripe Tax、PaymentIntent、原生 attestation 的真实调用不执行。provider idempotency key 由用户公开 ID、路由和 API 幂等键的 SHA-256 稳定计算。

`internal/platform/httpx/idempotency.go` 提供按 `(user_id, route, key)` 查询、request hash 冲突检测和响应重放能力。业务对象和幂等记录必须在同一事务中提交。M4 收口时把该 middleware 接到 M3/M4 所有用户写路由。

### Webhook、过期和退款

`backend/internal/payment` 负责：

- 读取原始 request body 并验证 Stripe 签名。
- 以 `(provider, provider_event_id)` 作为第一道幂等锁。
- 在同一事务锁定 payment attempt、order 和 reservation。
- `succeeded` 消费库存并将订单置为 `paid`。
- `payment_failed` 保留订单和预占。
- `canceled` 释放预占。
- 取消后迟到的成功事件保持订单 cancelled，并写自动退款 outbox。

`backend/internal/fulfillment` 负责 shipment 所有权和订单状态约束。退款只允许 admin 创建一次全额退款，锁定订单后先校验状态和库存策略，再记录 provider idempotency key；submitted 状态由 Worker 对账，真实 provider 不在本轮执行。

### API 与 Worker 装配

- `backend/cmd/api/main.go` 装配 M3、M4 路由、JWT、数据库池和 provider 实现。
- `backend/cmd/worker/main.go` 只连接数据库，不监听公网端口，启动后立即运行一次 expiry/reconciliation，再按分钟 ticker 调度。
- API 入口改动属于 T05 收口必需变更，虽然原 U017A/U018 文件白名单遗漏了入口文件；执行台账会补录该文件，不改变 unit 依赖和业务内容。

## 执行顺序

1. U017：库存预占、释放和最后一件库存并发竞争。
2. U017A：用户地址保存、校验和 HTTP 路由。
3. U018：checkout quote、订单创建、幂等、税费接口、原生 attestation 接口和 API 装配。
4. U019：支付 Webhook 状态机和 provider 边界。
5. U020：过期 reservation、Worker 启动调度和乱序状态保护。
6. U021：发货查询、退款状态机、退款对账和退款 Webhook 幂等。
7. T05 集成验证：使用隔离 PostgreSQL、fake tax/payment/attestation provider，验证订单、库存、reservation、payment、refund 和 outbox 最终状态。

每个 unit 遵循红测、确认失败、最小实现、Green、独立复核、evidence 和 completion commit。真实 Stripe、真实 App Attest/Play Integrity、真实 PaymentSheet 和真实退款不作为本轮 Green 条件，统一记录为 `provider_not_run` 或 `blocked_external`。

## 成功标准

- 两笔订单争抢最后库存时严格一成一败，库存最终值正确。
- checkout quote 和订单金额、地址、商品、库存策略均为不可变快照。
- 同一 API 幂等键同请求重放原响应，异请求返回 `IDEMPOTENCY_CONFLICT`。
- 付款成功、失败、取消、重复、乱序和事务重试符合状态机。
- 过期 Worker 启动即执行，并按分钟调度；重启不会遗漏过期 reservation。
- 发货和退款权限、状态、库存回补、Tax/Provider idempotency 边界符合契约。
- ThinkPad 隔离环境中完成所有非外部 provider 的 unit 和集成 Green。
- M4 evidence、执行台账和当前分支提交边界一致；不触碰现有服务、不部署、不使用生产凭据。

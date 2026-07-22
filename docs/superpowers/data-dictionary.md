# AURA 数据字典

所有金额字段为 `bigint` 美分，所有业务时间为 `timestamptz`，所有公开 ID 为 UUIDv7。可直接执行的字段类型、可空性、外键动作、检查约束、唯一与部分唯一索引以 [schema-contract.sql](contracts/schema-contract.sql) 为唯一真相；T02 必须将它拆成 goose 迁移，不得删改约束。

| 表 | 关键字段与约束 | 用途 |
|---|---|---|
| users | `clerk_user_id text unique not null`、`email text`、`role customer/operator/admin` | 本地身份与角色映射 |
| stones | `sku text unique`、`name`、`active boolean`、`inventory_mode finite/unlimited`、`image_file_id unique not null fk` | 可选水晶及已验证图片 |
| stone_prices | `stone_id fk`、`currency char(3)`、`unit_price_cents >= 0`、`active_from`、`active_to` | 历史价格，任一时刻每 stone/currency 仅一条有效价格 |
| inventory | `stone_id fk unique`、`on_hand integer >= 0`、`reserved integer >= 0`、`version integer` | 有限库存；可售量为 `on_hand-reserved` |
| designs | `user_id fk`、`status draft/saved`、`bead_size_mm`、`wrist_cm` | 用户设计 |
| design_items | `design_id fk`、`stone_id fk`、`position smallint check 1..3`、`unique(design_id, position)` | 最多三种水晶 |
| quotes | `kind design/checkout`；design quote 关联单个 design，checkout quote 保存 `cart_public_id`、全部来源 quote ID、购物袋哈希、聚合 item/address 快照、Stripe Tax calculation ID/税明细与 `expires_at` | 不可变报价快照；PaymentIntent 必须显式引用同一 checkout quote |
| carts/cart_items | `cart.user_id unique`、`cart_item.quote_id` | 用户当前购物袋 |
| shipping_addresses | `user_id fk`、`recipient_name`、`line1`、`city`、`state`、`postal_code`、`country=US`、`phone` | 地址；订单复制为快照 |
| shipping_rates | `name`、`amount_cents >= 0`、`active boolean`、`country=US` | 受审计的单一有效国内运费；bootstrap 建立首条记录，管理 API 原子替换 |
| orders | `user_id fk`、`status`、`currency`、`subtotal_cents`、`shipping_cents`、`tax_cents`、`total_cents`、`address_snapshot jsonb` | 成交事实；金额和地址永不回写 |
| order_items | `order_id fk`、`stone_id fk`、下单时不可变 `inventory_mode`、`stone_snapshot jsonb`、`quantity`、`unit_price_cents` | 成交项目与退款库存策略快照 |
| inventory_reservations | `unique(order_id, stone_id)`、`stone_id`、`quantity`、`status`、`expires_at`、`released_at` | 付款前库存预占；一笔订单可占用多种水晶 |
| payment_attempts | `order_id`、`stripe_payment_intent_id unique`、`status` | 支付尝试 |
| idempotency_records | `unique(user_id, route, idempotency_key)`、`request_hash`、`response_status`、`response_body` | 所有用户写请求的安全重放 |
| webhook_events | `provider=stripe`、`provider_event_id unique`、`received_at`、`processed_at` | Webhook 幂等 |
| shipments | `order_id fk`、`carrier`、`tracking_number`、`shipped_at` | 人工履约录入 |
| refunds | `order_id fk`、`amount_cents=orders.total_cents`、`restore_inventory boolean`、`reason`、Stripe refund/Tax refund ID | 首版仅一次全额退款；库存回补决定明确 |
| uploaded_files | `user_id fk`、`object_key unique`、`content_type`、`content_length <= 10MiB`、`sha256`、`pending/uploaded/rejected`、`uploaded_at`、`expires_at` | R2 上传槽位；HEAD 校验后才可被商品引用 |
| device_push_tokens | `user_id fk`、`token unique`、`platform ios/android`、`enabled` | Expo Push 设备登记与失效禁用 |
| outbox_jobs | `topic`、`payload jsonb`、`status pending/leased/complete/dead`、`attempts`、`available_at` | 事务外通知 |
| audit_logs | `actor_user_id`、`action`、`target_type`、`target_public_id`、`before jsonb`、`after jsonb` | 管理操作审计 |

## 状态转移

`pending_payment → paid → in_production → shipped → delivered`；`pending_payment → cancelled`；`paid|in_production|shipped|delivered → refunded`。只有 Stripe 已验证的成功事件可以进入 `paid`；operator/admin 只能将 `paid → in_production` 或 `shipped → delivered`，创建 shipment 的事务是唯一可将 `in_production → shipped` 的入口；admin 才可退款。每次转移必须写入 audit_logs 和 outbox_jobs。

价格区间由管理商品 API 独占维护：同一商品/货币当前开放价格被锁定；价格变化用单一 `now()` 关闭旧区间并创建新区间，金额未变不创建新记录。美国运费由管理 API 原子替换，任一时刻仅有一条 active 记录；首次有效费率只能由受控 bootstrap 命令建立。

## 并发规则

预占、过期、成功/失败/乱序 Webhook 与退款的精确事务顺序和竞态测试矩阵以 [checkout-state-machine.md](contracts/checkout-state-machine.md) 为唯一真相。Webhook 成功处理以 `(provider, provider_event_id)` 唯一约束为第一道幂等锁。

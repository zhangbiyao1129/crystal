# 结账、库存与 Stripe 状态机

设计项的 `bead_count` 是该水晶在一串手链中占用的珠数，也是订单和库存的唯一数量单位；不得由手围或客户端再次推导。购物袋可有多个未过期 quote；结账对全部 `cart_items.quote_id` 的每个 `item_snapshot[].stone_id` 聚合 `bead_count`，并创建一张订单及多行 order_items。对 `inventory_mode=finite` 的商品锁定对应 `inventory` 行；仅当 `on_hand - reserved >= requested` 时令 `reserved = reserved + requested` 并插入一行 `(order_id, stone_id)` active reservation。`inventory_mode=unlimited` 不读取 inventory、不建 reservation，也不参与 OUT_OF_STOCK 判断。随后插入 pending_payment order、payment attempt 和 outbox 记录。任一操作失败则整笔事务回滚并返回 `OUT_OF_STOCK`。

所有写请求均先查询 `idempotency_records(user_id, route, key)`：request hash 相同则原样重放已存的 HTTP 状态和响应 body；不同则返回 `IDEMPOTENCY_CONFLICT`。该表在创建业务对象的同一事务写入，`user_id`、`route`、`key` 组成唯一键。预留有效期固定为创建后 30 分钟。每分钟任务锁定过期 active reservation，减少 `reserved`，标为 expired 并将仍为 pending_payment 的订单改为 cancelled。

Stripe webhook 的处理顺序是：验证签名和 300 秒时间戳容差；插入 `(stripe, event_id)`，唯一冲突即 HTTP 200 且不执行任何业务写入；随后锁定 payment attempt、order 与全部 reservation。`payment_intent.succeeded` 只在订单仍为 pending_payment 时执行：对 finite reservation 执行 `on_hand = on_hand - quantity`、`reserved = reserved - quantity`、reservation=consumed，随后 payment=succeeded、order=paid，并写 audit/outbox。失败或取消事件只在 pending_payment 时释放有限库存 reservation 且将订单 cancelled。对已 paid 订单收到失败/取消/重复事件必须无副作用并记录审计原因。退款仅在 Stripe refund succeeded 后改变订单为 refunded；退款事务锁定 order 与所有 succeeded refunds，要求 `sum(succeeded.amount_cents)+requested <= orders.total_cents`。若 restore_inventory=true，仅按 finite order_items 聚合增加 on_hand，且每个 Stripe refund event 只能补一次。

必测竞态：两笔订单争抢最后 1 颗库存（一成一败）；同一幂等键的相同/不同请求；成功、失败、取消、重复成功、失败晚到；过期任务与成功 webhook 并发；退款重复 webhook。每个用例断言 `on_hand`、`reserved`、reservation、order、payment 和 outbox 的最终值。

运营订单状态接口只允许：operator/admin 将 paid 变为 in_production，operator/admin 将 shipped 变为 delivered；in_production 变为 shipped 只能由创建 shipment 成功的事务执行。任何其他目标状态或角色均返回 INVALID_STATE/FORBIDDEN，每次成功或拒绝的管理尝试都写 audit_logs；同一 Idempotency-Key 重放首个响应。

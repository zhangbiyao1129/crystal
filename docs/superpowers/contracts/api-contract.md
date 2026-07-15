# AURA API 契约

唯一可生成、可验证的 API 真相是同目录的 [openapi.yaml](openapi.yaml)。本文件只保留执行规则，表格与简写类型定义不再是契约来源。基础 URL 在部署时以 `AURA_PUBLIC_API_BASE_URL` 注入；受保护请求必须带 `Authorization: Bearer <Clerk access token>`。允许的 CORS origin 只能来自 `AURA_WEB_ORIGIN`、`AURA_EXPO_DEV_ORIGIN` 和 `AURA_EXPO_PROD_ORIGIN`，缺失时 API 拒绝启动。

| 方法与路径 | 请求 | 成功响应 | 失败码 |
|---|---|---|---|
| GET `/me` | 无 | user `{id,email,role}` | UNAUTHENTICATED |
| GET `/stones` | `cursor?` | `{items:[Stone],next_cursor?}`，仅 active | INVALID_CURSOR |
| POST `/designs` | `{bead_size_mm,wrist_cm,items:[{stone_id,position,bead_count}]}` | `Design` | INVALID_DESIGN, FORBIDDEN |
| POST `/designs/{id}/quotes` | 无请求体；生成 subtotal-only design quote | `Quote(kind=design)` | OUT_OF_STOCK, FORBIDDEN |
| GET/PUT `/cart` | PUT `{quote_ids:[uuid]}`，原子替换 1–10 个不重复 design quote | `Cart` | QUOTE_EXPIRED, FORBIDDEN |
| PUT `/checkout/shipping-address` | US address fields | `ShippingAddress` | INVALID_ADDRESS |
| POST `/checkout/quote` | header `Idempotency-Key`，`{cart_id,shipping_address_id}` | `Quote`，含 `checkout_quote_id` 和 Stripe Tax calculation 摘要 | CART_EMPTY, ADDRESS_REQUIRED, TAX_UNAVAILABLE |
| POST `/checkout/payment-intent` | header `Idempotency-Key`；原生客户端还必须同时带 `X-Native-Build-Id`、`X-Native-Platform`、`X-Native-Device-Id-SHA256`、`X-Native-Is-Physical: true`、一次性 `X-Native-Attestation`，Web 客户端全部省略；`{cart_id,shipping_address_id,checkout_quote_id}` | `{order_id,client_secret}` | IDEMPOTENCY_CONFLICT, OUT_OF_STOCK, QUOTE_EXPIRED, TAX_UNAVAILABLE |
| GET `/orders` | `cursor?`；原生客户端同时带与创建订单相同的 build/platform/device/physical headers，服务端先按这四项过滤再分页；Web 全部省略并返回所有本人订单 | `{items:[Order],next_cursor?}` | UNAUTHENTICATED, INVALID_INPUT |
| GET `/orders/{id}` | 原生客户端带与创建订单相同的 build/platform/device/physical 四个 header；Web 客户端全部省略 | `Order` | FORBIDDEN, NOT_FOUND |
| POST `/webhooks/stripe` | raw signed body | `{received:true}` | INVALID_SIGNATURE |
| POST `/uploads/presign` | operator/admin；`{content_type,content_length,sha256}` | `UploadSlot` | FORBIDDEN, INVALID_UPLOAD |
| POST `/uploads/{id}/complete` | operator/admin；空对象 | `UploadFile(status=uploaded)` | FORBIDDEN, UPLOAD_EXPIRED, UPLOAD_MISMATCH |
| GET `/admin/orders` | operator/admin；`cursor?`、`status?` | `{items:[Order],next_cursor?}` | FORBIDDEN, INVALID_CURSOR |
| GET `/admin/orders/{id}` | operator/admin | `Order` | FORBIDDEN, NOT_FOUND |
| POST `/admin/orders/{id}/shipments` | `{carrier,tracking_number}` | `Shipment` | FORBIDDEN, INVALID_STATE |
| POST `/admin/refunds` | **仅 admin**；header `Idempotency-Key`，`{order_id,restore_inventory,reason}`；仅全额，且只允许 `paid`、`in_production`、`shipped`、`delivered`；其他状态返回 `INVALID_STATE` 且不得调用 provider、回补库存或创建 Tax transaction | `Refund` | FORBIDDEN, INVALID_STATE |
| POST `/admin/refunds/{id}/retry` | header `Idempotency-Key`，`{reason}`；只重试既有 failed 记录并复用 provider key | `Refund` | FORBIDDEN, INVALID_STATE |
| GET `/admin/stones` | operator/admin；`cursor?`，含 inactive | `{items:[Stone],next_cursor?}` | FORBIDDEN, INVALID_CURSOR |
| POST/PATCH `/admin/stones` | `{sku,name,inventory_mode,unit_price_cents,active,image_file_id}` | `Stone` | FORBIDDEN, INVALID_INPUT, UPLOAD_NOT_READY |
| PATCH `/admin/inventory/{stone_id}` | `{on_hand,reason}` | `Inventory` | FORBIDDEN, INVALID_INPUT |
| PUT `/admin/shipping-rates/us` | `{name,amount_cents,reason}` | 单一 active `ShippingRate` | FORBIDDEN, IDEMPOTENCY_CONFLICT |

路径、类型、必填字段、状态码、错误 Envelope、分页和 `Idempotency-Key` 约束均以 `openapi.yaml` 为准。除 Stripe webhook 外，所有写接口必须带该 header，并按 (user_id, route, key) 与 request hash 安全重放；后端实现和 Web/Expo client 均只能由该文件生成或实现；任何接口变更必须先改 YAML，再更新夹具和生成物。

在 T03，AI 必须原样复制 `docs/superpowers/contracts/openapi.yaml` 到 `backend/api/openapi.yaml`，使用固定版本生成共享 TypeScript client 到 `apps/src/api/generated`，Web 与 Expo 均从该目录导入；运行 `npx @stoplight/prism-cli@5.12.0 mock backend/api/openapi.yaml` 回放每条路径的契约夹具。生成器版本、YAML 校验和命令写入 T03 evidence。

管理 API 的完整事务语义：商品创建或更新必须锁定该商品当前开放的 `stone_prices`；仅在 `unit_price_cents` 变化时，以同一事务的 `now()` 关闭旧区间并插入新价格，调用方不能传入生效时间。更新失败时商品、价格、图片关联和 audit 全部回滚。替换美国运费时锁住当前 active 行，将其 `active=false` 后插入新的 active 行；若并发请求触发部分唯一索引冲突，事务重试一次，仍冲突返回 `IDEMPOTENCY_CONFLICT`。两种写入均记录 before/after/reason 的审计日志。

上传仅允许 operator/admin。预签名 PUT 必须签入固定对象键、`Content-Type`、`Content-Length` 和 `x-amz-meta-sha256`；`complete` 对 R2 执行 HEAD，三者与槽位记录不一致、对象缺失或过期均标记 rejected 并返回 `UPLOAD_MISMATCH`。成功后只可从 pending 迁移至 uploaded。商品的 `image_file_id` 必须是调用方拥有且 uploaded 的文件；一个文件至多绑定一个商品。`GET /stones` 仅返回已绑定商品通过 `AURA_ASSET_PUBLIC_BASE_URL` 形成的 image_url，绝不返回 presigned URL 或 R2 凭据。

Stripe Tax 的 quote 必须保存 calculation ID、输入地址/商品/运费快照、税明细和金额；PaymentIntent 只能使用该未过期 quote 的 `total_cents`，并在订单中保存 calculation/transaction ID。支付成功、取消、失败和退款的 Tax 生命周期必须按 `checkout-state-machine.md` 执行；Tax provider 暂时失败时禁止创建 PaymentIntent，并返回 `TAX_UNAVAILABLE`。

观测必须遵守 [../observability.md](../observability.md)，包括 request/trace ID、脱敏 JSON 日志、`/healthz`、`/readyz`、内部 `/metrics`、Webhook/outbox/provider/备份告警和故障注入证据。订单地址输出使用不可变 `address_snapshot`，不得把用户可编辑地址表当作订单事实。

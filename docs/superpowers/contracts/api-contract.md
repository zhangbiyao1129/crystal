# AURA API 契约

唯一可生成、可验证的 API 真相是同目录的 [openapi.yaml](openapi.yaml)。本文件只保留执行规则，表格与简写类型定义不再是契约来源。基础 URL 在部署时以 `AURA_PUBLIC_API_BASE_URL` 注入；受保护请求必须带 `Authorization: Bearer <Clerk access token>`。允许的 CORS origin 只能来自 `AURA_WEB_ORIGIN`、`AURA_EXPO_DEV_ORIGIN` 和 `AURA_EXPO_PROD_ORIGIN`，缺失时 API 拒绝启动。

| 方法与路径 | 请求 | 成功响应 | 失败码 |
|---|---|---|---|
| GET `/me` | 无 | user `{id,email,role}` | UNAUTHENTICATED |
| GET `/stones` | `cursor?` | `{items:[Stone],next_cursor?}` | INVALID_CURSOR |
| POST `/designs` | `{bead_size_mm,wrist_cm,items:[{stone_id,position}]}` | `Design` | INVALID_DESIGN, FORBIDDEN |
| POST `/designs/{id}/quotes` | `{shipping_address_id}` | `Quote` | OUT_OF_STOCK, ADDRESS_REQUIRED |
| GET/PUT `/cart` | PUT `{quote_id}` | `Cart` | QUOTE_EXPIRED |
| PUT `/checkout/shipping-address` | US address fields | `ShippingAddress` | INVALID_ADDRESS |
| POST `/checkout/quote` | header `Idempotency-Key`，`{cart_id,shipping_address_id}` | `Quote` | CART_EMPTY, ADDRESS_REQUIRED |
| POST `/checkout/payment-intent` | header `Idempotency-Key`, `{cart_id}` | `{order_id,client_secret}` | IDEMPOTENCY_CONFLICT, OUT_OF_STOCK |
| GET `/orders` | `cursor?` | `{items:[Order],next_cursor?}` | UNAUTHENTICATED |
| GET `/orders/{id}` | 无 | `Order` | FORBIDDEN, NOT_FOUND |
| POST `/webhooks/stripe` | raw signed body | `{received:true}` | INVALID_SIGNATURE |
| POST `/uploads/presign` | operator/admin；`{content_type,content_length,sha256}` | `UploadSlot` | FORBIDDEN, INVALID_UPLOAD |
| POST `/uploads/{id}/complete` | operator/admin；空对象 | `UploadFile(status=uploaded)` | FORBIDDEN, UPLOAD_EXPIRED, UPLOAD_MISMATCH |
| POST `/admin/orders/{id}/shipments` | `{carrier,tracking_number}` | `Shipment` | FORBIDDEN, INVALID_STATE |
| POST `/admin/refunds` | header `Idempotency-Key`, `{order_id,amount_cents,restore_inventory,reason}` | `Refund` | FORBIDDEN, INVALID_STATE |
| POST/PATCH `/admin/stones` | `{sku,name,inventory_mode,unit_price_cents,active,image_file_id}` | `Stone` | FORBIDDEN, INVALID_INPUT, UPLOAD_NOT_READY |
| PATCH `/admin/inventory/{stone_id}` | `{on_hand,reason}` | `Inventory` | FORBIDDEN, INVALID_INPUT |
| PUT `/admin/shipping-rates/us` | `{name,amount_cents,reason}` | 单一 active `ShippingRate` | FORBIDDEN, IDEMPOTENCY_CONFLICT |

路径、类型、必填字段、状态码、错误 Envelope、分页和 `Idempotency-Key` 约束均以 `openapi.yaml` 为准。除 Stripe webhook 外，所有写接口必须带该 header，并按 (user_id, route, key) 与 request hash 安全重放；后端实现和 Web/Expo client 均只能由该文件生成或实现；任何接口变更必须先改 YAML，再更新夹具和生成物。

在 T03，AI 必须原样复制 `docs/superpowers/contracts/openapi.yaml` 到 `backend/api/openapi.yaml`，运行 `npx @openapitools/openapi-generator-cli generate -i backend/api/openapi.yaml -g typescript-fetch -o apps/mobile/src/api/generated`，并运行 `npx @stoplight/prism-cli mock backend/api/openapi.yaml` 回放每条路径的契约夹具。生成器版本、YAML 校验和命令写入 T03 evidence。

管理 API 的完整事务语义：商品创建或更新必须锁定该商品当前开放的 `stone_prices`；仅在 `unit_price_cents` 变化时，以同一事务的 `now()` 关闭旧区间并插入新价格，调用方不能传入生效时间。更新失败时商品、价格、图片关联和 audit 全部回滚。替换美国运费时锁住当前 active 行，将其 `active=false` 后插入新的 active 行；若并发请求触发部分唯一索引冲突，事务重试一次，仍冲突返回 `IDEMPOTENCY_CONFLICT`。两种写入均记录 before/after/reason 的审计日志。

上传仅允许 operator/admin。预签名 PUT 必须签入固定对象键、`Content-Type`、`Content-Length` 和 `x-amz-meta-sha256`；`complete` 对 R2 执行 HEAD，三者与槽位记录不一致、对象缺失或过期均标记 rejected 并返回 `UPLOAD_MISMATCH`。成功后只可从 pending 迁移至 uploaded。商品的 `image_file_id` 必须是调用方拥有且 uploaded 的文件；一个文件至多绑定一个商品。`GET /stones` 仅返回已绑定商品通过 `AURA_ASSET_PUBLIC_BASE_URL` 形成的 image_url，绝不返回 presigned URL 或 R2 凭据。

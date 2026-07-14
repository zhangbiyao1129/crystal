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
| POST `/admin/orders/{id}/shipments` | `{carrier,tracking_number}` | `Shipment` | FORBIDDEN, INVALID_STATE |
| POST `/admin/refunds` | header `Idempotency-Key`, `{order_id,amount_cents,restore_inventory,reason}` | `Refund` | FORBIDDEN, INVALID_STATE |
| POST/PATCH `/admin/stones` | `{sku,name,inventory_mode,unit_price_cents,active}` | `Stone` | FORBIDDEN, INVALID_INPUT |
| PATCH `/admin/inventory/{stone_id}` | `{on_hand,reason}` | `Inventory` | FORBIDDEN, INVALID_INPUT |

路径、类型、必填字段、状态码、错误 Envelope、分页和 `Idempotency-Key` 约束均以 `openapi.yaml` 为准。除 Stripe webhook 外，所有写接口必须带该 header，并按 (user_id, route, key) 与 request hash 安全重放；后端实现和 Web/Expo client 均只能由该文件生成或实现；任何接口变更必须先改 YAML，再更新夹具和生成物。

在 T03，AI 必须原样复制 `docs/superpowers/contracts/openapi.yaml` 到 `backend/api/openapi.yaml`，运行 `npx @openapitools/openapi-generator-cli generate -i backend/api/openapi.yaml -g typescript-fetch -o apps/mobile/src/api/generated`，并运行 `npx @stoplight/prism-cli mock backend/api/openapi.yaml` 回放每条路径的契约夹具。生成器版本、YAML 校验和命令写入 T03 evidence。

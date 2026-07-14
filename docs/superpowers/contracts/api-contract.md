# AURA API 契约

基础 URL：`https://api.<domain>/v1`。受保护请求必须带 `Authorization: Bearer <Clerk access token>`；CORS 仅允许 `https://<web-domain>`、Expo development origin 和生产 App。所有成功响应为 `{ "data": ... , "request_id": "uuid" }`；所有错误为 `{ "error": { "code": "...", "message": "..." }, "request_id": "uuid" }`。

| 方法与路径 | 请求 | 成功响应 | 失败码 |
|---|---|---|---|
| GET `/me` | 无 | user `{id,email,role}` | UNAUTHENTICATED |
| GET `/stones` | `cursor?` | `{items:[Stone],next_cursor?}` | INVALID_CURSOR |
| POST `/designs` | `{bead_size_mm,wrist_cm,items:[{stone_id,position}]}` | `Design` | INVALID_DESIGN, FORBIDDEN |
| POST `/designs/{id}/quotes` | `{shipping_address_id}` | `Quote` | OUT_OF_STOCK, ADDRESS_REQUIRED |
| GET/PUT `/cart` | PUT `{quote_id}` | `Cart` | QUOTE_EXPIRED |
| PUT `/checkout/shipping-address` | US address fields | `ShippingAddress` | INVALID_ADDRESS |
| GET `/checkout/quote?cart_id=` | 无 | `Quote` | CART_EMPTY |
| POST `/checkout/payment-intent` | header `Idempotency-Key`, `{cart_id}` | `{order_id,client_secret}` | IDEMPOTENCY_CONFLICT, OUT_OF_STOCK |
| GET `/orders/{id}` | 无 | `Order` | FORBIDDEN, NOT_FOUND |
| POST `/webhooks/stripe` | raw signed body | `{received:true}` | INVALID_SIGNATURE |
| POST `/admin/orders/{id}/shipments` | `{carrier,tracking_number}` | `Shipment` | FORBIDDEN, INVALID_STATE |
| POST `/admin/refunds` | header `Idempotency-Key`, `{order_id,amount_cents,restore_inventory,reason}` | `Refund` | FORBIDDEN, INVALID_STATE |
| POST/PATCH `/admin/stones` | `{sku,name,inventory_mode,unit_price_cents,active}` | `Stone` | FORBIDDEN, INVALID_INPUT |
| PATCH `/admin/inventory/{stone_id}` | `{on_hand,reason}` | `Inventory` | FORBIDDEN, INVALID_INPUT |

`Stone={id,sku,name,unit_price_cents,currency,active}`；`Design={id,bead_size_mm,wrist_cm,items:[{stone_id,position}],status}`；`ShippingAddress={id,recipient_name,line1,line2?,city,state,postal_code,country:"US",phone}`；`Quote={id,expires_at,subtotal_cents,shipping_cents,tax_cents,total_cents,currency}`；`Cart={id,items:[{id,quote:Quote,quantity}]}`；`Shipment={id,carrier,tracking_number,shipped_at}`；`Order={id,status,items:[{stone_snapshot,quantity,unit_price_cents}],subtotal_cents,shipping_cents,tax_cents,total_cents,currency,address:ShippingAddress,shipment?,created_at}`；`Inventory={stone_id,on_hand,reserved,available}`；`Refund={id,order_id,amount_cents,restore_inventory,status}`。`Idempotency-Key` 长度 16-128，服务端对同一用户、路径、key、请求 body hash 重放首次成功结果；同 key 不同 body 返回 `IDEMPOTENCY_CONFLICT`。

在 T03，AI 必须将本文件逐字转换为 `backend/api/openapi.yaml`，运行 `npx @openapitools/openapi-generator-cli generate -i backend/api/openapi.yaml -g typescript-fetch -o apps/mobile/src/api/generated`，并运行 `npx @stoplight/prism-cli mock backend/api/openapi.yaml` 回放每条路径的契约夹具。生成器版本及命令写入 T03 evidence。

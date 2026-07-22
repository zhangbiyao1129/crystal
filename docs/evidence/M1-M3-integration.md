# M1-M3 后端联调证据

## 联调范围

- 日期：2026-07-18
- 目标：验证 M1 基础 API、M2 JWT 认证与 M3 商品设计报价购物袋在同一真实 API 进程和 PostgreSQL 中协同工作。
- 支付范围：未接入 Stripe、PaymentIntent、Webhook 或退款；本次联调不依赖真实支付链路。
- 验证提交：`6911590 fix(test): 拆分 API 联调种子语句`

## 真实 API 联调

- 测试：`TestM1M3AuthenticatedAPIFlow`
- 命令：

```text
cd backend
go test ./tests/integration -run '^TestM1M3AuthenticatedAPIFlow$' -count=1
```

- 执行环境：ThinkPad `zhang-ThinkPad-T480`
- 隔离目录：`/root/aura-m1-m3-api-flow-1784357923`
- 结果：PASS，退出码 0。
- 验证内容：
  - 四份数据库迁移执行成功。
  - 真实 `cmd/api` 二进制构建并启动成功。
  - `GET /healthz` 返回 200。
  - `GET /stones` 返回已 seed 的活动商品。
  - 测试 RSA JWT 被真实认证中间件验证。
  - 首次认证请求在数据库创建本地用户。
  - 认证用户完成 `POST /designs`、`POST /designs/{id}/quotes`、`PUT /cart`、`GET /cart`。
  - 第二个用户读取第一个用户的设计返回 404。

## 相关包复验

- 命令：

```text
cd backend
go test ./cmd/api ./internal/auth ./internal/catalog ./internal/design ./internal/quote ./internal/cart ./internal/platform/httpx
go test ./tests/integration -run '^(TestM1M3AuthenticatedAPIFlow|TestM3SQLCommerceFlow)$' -count=1
```

- 执行环境：ThinkPad `zhang-ThinkPad-T480`
- 隔离目录：`/root/aura-m1-m3-final-1784357950`
- 结果：所有列出包和测试均 PASS，退出码 0。

## 边界与未覆盖项

- 本机未安装 Docker，因此本地只能确认测试编译并进入容器启动步骤；真实容器验证在 ThinkPad 完成。
- 本证据不代表真实支付通过；Stripe 测试环境、Webhook、退款和真机 PaymentSheet 保留到最终支付验收阶段。
- M3 写接口的 `Idempotency-Key` 安全重放仍属于后续统一 checkout/支付阶段；本联调验证的是当前 M1-M3 业务 happy path 和认证/归属边界。

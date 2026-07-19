# 清理验收阻塞实现计划

> **面向 AI 代理的工作者：** 使用 superpowers:executing-plans 逐任务实现此计划。步骤使用复选框（`- [ ]`）语法来跟踪进度。

**目标：** 补齐 OpenAPI 已声明但实际未挂载的用户与后台查询/库存路由，并保持 ThinkPad staging 的部署、迁移和外部依赖边界可重复验收。

**架构：** 复用现有 chi 路由、中间件、SQL service、UUIDv7 游标和 JSON envelope。用户信息由认证上下文直接返回，后台用户、订单和库存使用现有 SQL service 的事务/审计/idempotency 模式，不新增独立框架。

**技术栈：** Go 1.24、chi、pgx、PostgreSQL 16、Minitest、Docker Compose。

---

### 任务 1：补齐当前用户和后台用户列表

**文件：**
- 创建：`backend/internal/auth/http.go`
- 修改：`backend/internal/auth/http_test.go`
- 修改：`backend/internal/admin/service.go`
- 修改：`backend/internal/admin/http.go`
- 修改：`backend/internal/admin/http_test.go`
- 修改：`backend/cmd/api/main.go`
- 修改：`backend/cmd/api/main_test.go`

- [ ] **步骤 1：编写失败测试**

覆盖：
- 已认证 `GET /me` 返回 `data.id/email/role`
- 未认证 `GET /me` 返回 401
- 管理员 `GET /admin/users` 返回用户分页
- customer 访问 `GET /admin/users` 返回 403
- 非法 cursor 返回 400

- [ ] **步骤 2：运行测试确认失败**

运行：
`cd backend && go test ./internal/auth ./internal/admin ./cmd/api -run 'Test(Me|AdminUsers|AdminUserList)' -count=1`

预期：`/me` 和 `/admin/users` 路由未注册或服务接口缺失导致失败。

- [ ] **步骤 3：实现最小代码**

新增 `auth.CurrentUser` handler，复用 `auth.UserFromContext` 和 `httpx.WriteEnvelope`；在 admin service 增加 `ListUsers`，按 `public_id` 正序分页；在 `admin.Routes` 注册 `GET /admin/users`；在 API router 通过认证和 admin role 中间件挂载。

- [ ] **步骤 4：运行测试确认通过**

运行：
`cd backend && go test ./internal/auth ./internal/admin ./cmd/api -run 'Test(Me|AdminUsers|AdminUserList)' -count=1`

预期：全部通过。

### 任务 2：补齐后台订单查询

**文件：**
- 修改：`backend/internal/order/orders.go`
- 修改：`backend/internal/order/orders_test.go`
- 修改：`backend/cmd/api/main.go`
- 修改：`backend/cmd/api/main_test.go`

- [ ] **步骤 1：编写失败测试**

覆盖：
- `GET /admin/orders` 需要 admin role
- 管理员列表返回订单和分页 cursor
- `GET /admin/orders/{id}` 返回任意订单
- 不存在订单返回 404

- [ ] **步骤 2：运行测试确认失败**

运行：
`cd backend && go test ./internal/order ./cmd/api -run 'Test(AdminOrder|AdminOrders)' -count=1`

预期：后台订单路由未注册，测试失败。

- [ ] **步骤 3：实现最小代码**

扩展订单查询接口，复用 `scanOrder`、`loadItems` 和订单响应结构；增加 admin actor 校验与 SQL 分页查询；注册 `GET /admin/orders` 和 `GET /admin/orders/{id}`，由 API router 统一套 admin role 中间件。

- [ ] **步骤 4：运行测试确认通过**

运行：
`cd backend && go test ./internal/order ./cmd/api -run 'Test(AdminOrder|AdminOrders)' -count=1`

预期：全部通过。

### 任务 3：补齐后台库存调整

**文件：**
- 修改：`backend/internal/catalog/admin_service.go`
- 修改：`backend/internal/catalog/admin_http.go`
- 修改：`backend/internal/catalog/admin_http_test.go`
- 修改：`backend/cmd/api/main.go`
- 修改：`backend/cmd/api/main_test.go`

- [ ] **步骤 1：编写失败测试**

覆盖：
- `PATCH /admin/inventory/{stone_id}` 需要 admin role
- `on_hand` 不能为负数，reason 不能为空
- 成功调整返回 `stone_id/on_hand/reserved/available`
- 库存调整写入审计日志并支持 idempotency replay

- [ ] **步骤 2：运行测试确认失败**

运行：
`cd backend && go test ./internal/catalog ./cmd/api -run 'Test(AdminInventory|InventoryAdjustment)' -count=1`

预期：库存接口和 service 方法尚不存在，测试失败。

- [ ] **步骤 3：实现最小代码**

在事务中锁定 `inventory` 行，校验 `on_hand >= reserved`，更新库存版本，写入审计和 outbox，保存 idempotency response；注册 `PATCH /admin/inventory/{stone_id}` 并复用现有 admin role 中间件。

- [ ] **步骤 4：运行测试确认通过**

运行：
`cd backend && go test ./internal/catalog ./cmd/api -run 'Test(AdminInventory|InventoryAdjustment)' -count=1`

预期：全部通过。

### 任务 4：完整回归与 ThinkPad staging 验收

**文件：**
- 修改：`infra/observability/test_scripts_contract.rb`
- 修改：`infra/observability/production-acceptance-test.sh`（仅在契约验证需要时）
- 修改：`docs/superpowers/evidence/U028.md`（记录实际结果）

- [ ] **步骤 1：增加 OpenAPI route parity 测试**

让测试从 `backend/api/openapi.yaml` 读取关键路径，确认 `/me`、后台用户、后台订单、库存调整已在运行 router 中返回受保护状态，而不是 404。

- [ ] **步骤 2：运行本地验证**

运行：
`cd backend && go test ./... -count=1`
`go vet ./...`
`cd .. && ruby infra/observability/test_scripts_contract.rb`

- [ ] **步骤 3：重新部署 ThinkPad staging**

使用独立测试项目先验证新库，再对 `aura-staging` 执行迁移重跑、API/Worker/Caddy 重建和健康检查。

- [ ] **步骤 4：执行业务验收**

验证 `/me`、设计、报价、购物车、管理员用户、管理员订单、库存调整和权限边界；外部支付、R2、真实设备证明和通知仍按受控失败/资源缺失分类。

---

**外部资源边界：** Stripe、R2、Clerk 原生证明、Expo/Resend 需要真实非密钥标识和凭据注入后才能完成在线验收；本计划不生成、记录或伪造这些凭据。

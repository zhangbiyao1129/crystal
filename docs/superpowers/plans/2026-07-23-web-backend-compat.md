# Web 前端后端兼容实现计划

> **面向 AI 代理的工作者：** 使用 superpowers:executing-plans 逐任务实现此计划。步骤使用复选框（`- [ ]`）语法来跟踪进度。

**目标：** 在保留现有 Web 页面交互的前提下，让页面预留的设计保存、购物袋替换和结算报价调用与现有 Go API、数据库和 OpenAPI 契约一致。

**架构：** 以 `backend/api/openapi.yaml` 和 Go 路由为后端事实源，先核对 Web 生成客户端发送的 snake_case 请求与响应归一化逻辑，再通过后端适配和契约测试解决不兼容。后端 Web 边界接受目录 SKU、零起始位置和省略的颗数，并在进入核心业务前归一化为 UUIDv7、1 起始位置和按手围/珠径计算的颗数。运营后台当前是演示数据，不在第一轮强行接入真实 API。

**技术栈：** Next.js/TypeScript、OpenAPI 生成 Web 客户端、Go、chi、PostgreSQL、Go 单元测试。

---

### 任务 1：建立兼容基线与接口矩阵

**文件：**
- 读取：`app/page.tsx`
- 读取：`apps/src/api/generated/web-client.mjs`
- 读取：`apps/src/api/web-commerce.mjs`
- 读取：`backend/api/openapi.yaml`
- 读取：`backend/cmd/api/main.go`
- 读取：`backend/internal/design/http.go`
- 读取：`backend/internal/cart/http.go`
- 读取：`backend/internal/order/status_http.go`

- [ ] **步骤 1：运行基线检查**

运行：

```bash
cd backend && go test ./... -count=1
pnpm build
```

记录失败项；若失败属于既有环境依赖，标记为基线失败，不把它归因于本次改动。

- [ ] **步骤 2：生成接口矩阵**

逐项记录 HTTP 方法、路径、鉴权要求、请求字段、响应字段、错误格式和幂等键，并特别核对 `createDesign`、`replaceCart`、`repriceCheckout` 三个操作。

- [ ] **步骤 3：提交基线记录**

```bash
git add docs/superpowers/plans/2026-07-23-web-backend-compat.md
git commit -m "docs: 添加 Web 后端兼容实施计划"
```

### 任务 2：补齐 Web 设计保存兼容性

**文件：**
- 修改：`backend/internal/design/http.go`
- 修改：`backend/internal/design/http_test.go`
- 修改：`backend/api/openapi.yaml`
- 生成：`apps/src/api/generated/web-client.mjs`（仅在契约变更后通过既有脚本生成）

- [ ] **步骤 1：编写失败的 HTTP 契约测试**

覆盖 `POST /designs` 的 `bead_size_mm`、`wrist_cm`、`items[].stone_id`、`items[].position` 字段，验证未认证返回统一错误 envelope、认证请求返回 `201` 且数据字段可被 Web 客户端读取。

- [ ] **步骤 2：运行测试确认失败**

运行：`cd backend && go test ./internal/design -run 'Test.*Web|Test.*Create' -count=1`

- [ ] **步骤 3：实现最小后端适配**

只调整请求解码、响应 envelope 或字段映射中实际不一致的部分，复用现有 Service、鉴权和幂等逻辑，不新增平行设计模型。

- [ ] **步骤 4：运行测试确认通过**

运行：`cd backend && go test ./internal/design -count=1`

- [ ] **步骤 5：验证 Web 兼容数据归一化**

验证 `aqua` 等 SKU、零起始位置和省略 `bead_count` 会在服务边界转换为可持久化的 UUIDv7、1 起始位置和总颗数分配；未知 SKU 返回 `INVALID_DESIGN`。

### 任务 3：补齐购物袋与结算报价兼容性

**文件：**
- 修改：`backend/internal/cart/http.go`
- 修改：`backend/internal/cart/http_test.go`
- 修改：`backend/internal/order/status_http.go` 或实际结算 HTTP 文件
- 修改：对应 Go 测试文件
- 修改：`backend/api/openapi.yaml`（仅发现契约差异时）

- [ ] **步骤 1：编写失败的请求/响应测试**

验证 `PUT /cart` 接受去重后的 `quote_ids`，以及 `POST /checkout/quote` 接受 `cart_id`、`shipping_address_id` 并返回 `checkout_quote_id`、`subtotal_cents`、`shipping_cents`、`tax_cents`、`total_cents` 等 Web 归一化所需字段。

- [ ] **步骤 2：运行测试确认失败**

运行：`cd backend && go test ./internal/cart ./internal/order -run 'Test.*Cart|Test.*Checkout|Test.*Quote' -count=1`

- [ ] **步骤 3：实现最小兼容改动**

保持金额为美分整数、数据库 migration 只追加、错误使用现有 `error` envelope；不改变订单状态机和支付业务规则。

- [ ] **步骤 4：运行测试确认通过**

运行：`cd backend && go test ./internal/cart ./internal/order -count=1`

### 任务 3A：准备 Web 测试目录数据

**文件：**
- 修改：`backend/cmd/bootstrap-catalog/main.go`
- 修改：`backend/internal/admin/bootstrap_test.go`

- [ ] **步骤 1：写入六种 Web SKU 的失败验收**

验证 bootstrap 运行两次后仅保留六种活动 Web SKU（`aqua`、`clear`、`citrine`、`rose`、`smoky`、`amethyst`），每种都有占位图片、USD 价格和库存。

- [ ] **步骤 2：实现幂等目录 bootstrap**

使用唯一 `object_key` 和 SKU；旧 `aura-bootstrap-stone` 标记为非活动，不删除历史数据。

- [ ] **步骤 3：在 ThinkPad 验证**

运行：`ssh thinkpad 'cd /root/aura-staging-20260719-01/backend && go test ./internal/admin -run TestBootstrapCatalog -count=1'`

### 任务 4：契约生成与全量验证

**文件：**
- 修改：仅由 OpenAPI 生成器更新的 `apps/src/api/generated/*` 文件
- 修改：必要时更新 `docs/superpowers/contracts/` 中当前契约说明

- [ ] **步骤 1：重新生成共享客户端**

运行项目既有 OpenAPI 生成命令，并执行：`scripts/check-openapi-generated.sh`。

- [ ] **步骤 2：运行后端验证**

运行：`cd backend && go test ./... -count=1 && go vet ./...`

- [ ] **步骤 3：运行 Web 验证**

运行：`pnpm build && pnpm test && pnpm lint`

- [ ] **步骤 4：复核改动边界**

运行：`git diff --stat main...HEAD`、`git diff --check` 和 `git status --short`，确认没有修改演示后台页面、没有改写已交付 migration、没有提交凭据。

- [ ] **步骤 5：提交兼容改动**

```bash
git add backend apps/src/api/generated backend/api/openapi.yaml docs
git commit -m "fix: 对齐 Web 页面与后端接口契约"
```

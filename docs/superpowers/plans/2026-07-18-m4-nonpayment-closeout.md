# M4 非支付收口实现计划

> **面向 AI 代理的工作者：** 必需子技能：使用 superpowers:subagent-driven-development（推荐）或 superpowers:executing-plans 逐任务实现此计划。步骤使用复选框（`- [ ]`）语法来跟踪进度。

**目标：** 在没有真实支付供应商环境的前提下，补齐 M4 U017-U021 的 SQL 持久化验证、机器证据和执行台账，并把支付供应商边界明确保留为未执行。

**架构：** 复用现有 PostgreSQL migration、`pgxpool`、SQL repository/service 和集成测试容器，在 `backend/tests/integration` 增加一组真实 SQL 路径测试。测试只注入本地 fake attestation/refund provider 来验证事务与状态机，不把 fake 结果写成 Stripe 在线成功。验证完成后在 ThinkPad 隔离副本中运行完整 Go 测试、Race、Vet 和 PostgreSQL 集成，再更新图谱和证据。

**技术栈：** Go 1.24、`pgx/v5`、PostgreSQL 16、Docker Compose、Go test、Go race、Go vet、codebase-memory。

---

## 文件清单

- 创建：`backend/tests/integration/m4_sql_closeout_test.go`
  - 覆盖 SQL checkout 事务与幂等、库存预占/过期释放、履约发货、原生证明 SQL 生命周期、Webhook SQL 幂等与退款 SQL 状态推进。
- 创建：`docs/evidence/U017.md`、`docs/evidence/U017A.md`、`docs/evidence/U018.md`、`docs/evidence/U019.md`、`docs/evidence/U020.md`、`docs/evidence/U021.md`
  - 记录每个 execution unit 的 Red/Green、ThinkPad 命令、退出码、代码提交和未执行 provider 边界。
- 创建：`docs/evidence/results/U017.json`、`docs/evidence/results/U017A.json`、`docs/evidence/results/U018.json`、`docs/evidence/results/U019.json`、`docs/evidence/results/U020.json`、`docs/evidence/results/U021.json`
  - 记录机器可读的测试结果、验证 commit、环境和清理结果。
- 修改：`docs/evidence/T05.md`
  - 将旧的开发中状态替换为非支付收口结果，并保留真实支付未执行说明。
- 修改：`docs/superpowers/execution-units.yaml`
  - 只把已有实现且有新证据的 U017-U021 更新为与事实一致的状态和提交锚点。
- 修改：`docs/superpowers/agent-execution-manifest.yaml`
  - 更新 T05 状态与非支付 evidence 映射；不移除 provider/device 未执行门禁。
- 修改：`docs/superpowers/milestones.md`
  - 更新 M4 进度、最近验证和进入 M5 前仍需外部支付/原生资源的事项。
- 创建：`docs/superpowers/specs/2026-07-18-m4-nonpayment-closeout-design.md`
  - 已在设计阶段提交，作为本计划的边界来源。
- 创建：`docs/superpowers/plans/2026-07-18-m4-nonpayment-closeout.md`
  - 本实现计划。

### 任务 1：建立测试夹具并覆盖 SQL 库存、过期与履约

**文件：**
- 创建：`backend/tests/integration/m4_sql_closeout_test.go`

- [ ] **步骤 1：编写失败的 SQL 路径测试**

新增以下测试名称和断言：

```go
func TestM4SQLInventoryExpiryAndFulfillment(t *testing.T)
```

测试启动唯一容器并执行四个 migration，插入一个用户、一个有限库存 stone、一个 pending order 和 order item。先通过 `order.NewSQLInventoryRepository(pool).Reserve` 验证 `inventory.reserved` 和 `inventory_reservations.status='active'`，再把 reservation `expires_at` 设为过去并调用 `order.RunSQLExpiryOnce`，断言 reservation 变为 `expired`、订单变为 `cancelled`、库存 `reserved=0`。随后插入一个 `in_production` 订单，通过 `fulfillment.NewSQLService(pool).CreateShipment` 创建发货单，再通过 `GetShipment` 验证归属查询和订单变为 `shipped`。

- [ ] **步骤 2：运行测试确认当前缺少覆盖**

运行：

```bash
cd backend
go test ./tests/integration -run '^TestM4SQLInventoryExpiryAndFulfillment$' -count=1
```

预期：测试文件尚不存在，命令失败；该失败只作为新测试的 Red 起点，不改变现有实现。

- [ ] **步骤 3：实现最小测试夹具**

在同一测试文件内添加专用 helper：

- `startM4Postgres(t)`：使用唯一容器名、动态本地端口和 `t.Cleanup`；
- `applyAllMigrations(t, container)`：按 `000001_identity.sql` 到 `000004_assets_notifications.sql` 顺序执行；
- `connectM4Pool(t, container)`：读取 `docker port` 后建立 `pgxpool`；
- `seedM4UserStoneOrder(t, pool, status, expiresAt)`：只插入测试所需的公开 UUIDv7 数据；
- `queryM4Int` / `queryM4String`：减少重复扫描代码，不改变生产代码。

- [ ] **步骤 4：运行测试确认通过**

运行：

```bash
cd backend
go test ./tests/integration -run '^TestM4SQLInventoryExpiryAndFulfillment$' -count=1
```

预期：本机若没有 Docker，明确记录环境阻塞；ThinkPad 隔离环境必须退出码为 `0`。

- [ ] **步骤 5：提交任务 1**

```bash
git add backend/tests/integration/m4_sql_closeout_test.go
git commit -m "test(M4): 覆盖库存过期与履约 SQL 路径"
```

### 任务 2：覆盖原生证明 SQL 生命周期和状态边界

**文件：**
- 修改：`backend/tests/integration/m4_sql_closeout_test.go`

- [ ] **步骤 1：编写失败测试**

新增：

```go
func TestM4SQLNativeAttestationLifecycle(t *testing.T)
```

使用固定时钟和始终成功的本地 verifier，断言：

- 相同 binding 的新 challenge 会关闭旧 challenge；
- 正确 binding 可以 verify；
- verify 后再次 verify 返回 `nativeattestation.ErrInvalidState`；
- 过期 challenge 返回 `nativeattestation.ErrExpired`；
- 将 token 绑定到 checkout quote 的 `ConsumeTx` 后，再次消费返回 `nativeattestation.ErrAlreadyConsumed`；
- 数据库中 token hash、`verified_at`、`consumed_at` 和 quote 关联字段与状态一致。

- [ ] **步骤 2：运行测试确认失败**

```bash
cd backend
go test ./tests/integration -run '^TestM4SQLNativeAttestationLifecycle$' -count=1
```

预期：测试尚不存在而失败；若暴露现有 SQL 行为缺陷，先保留失败输出并定位生产路径。

- [ ] **步骤 3：实现最小测试 verifier、时钟和 quote 夹具**

只在测试文件中增加：

```go
type m4AttestationVerifier struct{}
func (m4AttestationVerifier) Verify(context.Context, nativeattestation.Challenge, string) error { return nil }
```

使用 `uuid.NewV7()` 生成 checkout quote 公开 ID，并插入满足 `quotes` 外键/唯一约束的最小记录；不添加生产导出函数。

- [ ] **步骤 4：运行测试确认通过**

```bash
cd backend
go test ./tests/integration -run '^TestM4SQLNativeAttestationLifecycle$' -count=1
```

- [ ] **步骤 5：提交任务 2**

```bash
git add backend/tests/integration/m4_sql_closeout_test.go
git commit -m "test(M4): 覆盖原生证明 SQL 生命周期"
```

### 任务 3：覆盖 SQL checkout、Webhook、退款和幂等边界

**文件：**
- 修改：`backend/tests/integration/m4_sql_closeout_test.go`

- [ ] **步骤 1：编写失败测试**

新增：

```go
func TestM4SQLCheckoutIdempotencyAndRepriceBoundary(t *testing.T)
```

使用 fake tax provider 和 fake payment-intent provider，插入属于同一用户的 checkout quote、cart、shipping address、库存和原生 attestation token。通过 `order.NewSQLCheckoutService` 断言：

- 相同用户、相同请求和相同幂等键返回同一个订单结果，不创建第二个订单或 payment attempt；
- 相同幂等键但请求内容变化返回 `httpx.ErrIdempotencyConflict`；
- quote 当前价格变化后 checkout 仍使用 quote snapshot；
- 有限库存已预占，payment provider 仍只处于本地 fake boundary；
- 订单的 native association 和 attestation consumption 在同一 SQL 事务中提交。

新增：

```go
func TestM4SQLWebhookAndRefundLifecycle(t *testing.T)
```

准备 pending payment、paid、in production 三类订单及 payment attempt、reservation、order item。断言：

- `payment_intent.succeeded` 首次处理会消费 reservation、更新 payment attempt/order，并写入 webhook processed；
- 同一 event ID 第二次处理没有第二次副作用；
- `payment_intent.canceled` 会释放 reservation 并取消订单；
- 管理员 SQL refund 要求原因、全额和 `restore_inventory` 策略，重复相同幂等键返回相同记录，变更请求体返回冲突；
- 本地 fake refund provider 返回 `failed` 时退款变为 `failed`；
- 返回 `succeeded` 时退款变为 `succeeded`，写入 provider IDs，并且 `restore_inventory=true` 只回补一次；
- 重复退款事件不重复回补库存；
- `RunSQLRefundReconciliationOnce` 只处理 submitted 退款，`unknown` 不改变状态。

- [ ] **步骤 2：运行测试确认失败**

```bash
cd backend
go test ./tests/integration -run '^TestM4SQLWebhookAndRefundLifecycle$' -count=1
```

预期：测试尚不存在而失败；若生产 SQL 路径失败，按实际错误补最小修复，不绕过断言。

- [ ] **步骤 3：实现最小 fake provider 与数据库夹具**

测试 fake 实现 `tax.Provider`、`order.PaymentIntentProvider` 和 `payment.RefundReconciliationProvider`，只返回固定的本地测试结果，不访问网络、不写配置、不记录秘密。fake payment/tax 结果只证明本地事务和 provider boundary 被正确调用，不能作为 Stripe 在线证据。

- [ ] **步骤 4：运行测试确认通过**

```bash
cd backend
go test ./tests/integration -run '^TestM4SQLWebhookAndRefundLifecycle$' -count=1
```

- [ ] **步骤 5：提交任务 3**

```bash
git add backend/tests/integration/m4_sql_closeout_test.go
git commit -m "test(M4): 覆盖支付事件与退款 SQL 状态机"
```

### 任务 4：生成 U017-U021 证据并同步台账

**文件：**
- 创建：`docs/evidence/U017.md`、`docs/evidence/U017A.md`、`docs/evidence/U018.md`、`docs/evidence/U019.md`、`docs/evidence/U020.md`、`docs/evidence/U021.md`
- 创建：`docs/evidence/results/U017.json`、`docs/evidence/results/U017A.json`、`docs/evidence/results/U018.json`、`docs/evidence/results/U019.json`、`docs/evidence/results/U020.json`、`docs/evidence/results/U021.json`
- 修改：`docs/evidence/T05.md`
- 修改：`docs/superpowers/execution-units.yaml`
- 修改：`docs/superpowers/agent-execution-manifest.yaml`
- 修改：`docs/superpowers/milestones.md`

- [ ] **步骤 1：先记录当前测试提交和待验证命令**

每份 U017-U021 证据都写明：

- `implementation_commit` 为已有生产实现提交；
- 新 SQL 集成测试提交；
- ThinkPad 验证 commit；
- 定向、Race、Vet、全仓测试命令；
- 退出码和隔离容器清理结果；
- 对应的非支付断言；
- `provider_not_run` / `device_not_run` 项。

- [ ] **步骤 2：运行文档和 YAML 结构校验**

```bash
git diff --check
ruby docs/superpowers/scripts/validate-yaml-unique-keys.rb docs/superpowers/agent-execution-manifest.yaml docs/superpowers/execution-units.yaml
```

预期：无空白错误、无重复 YAML key。

- [ ] **步骤 3：提交证据与台账**

```bash
git add docs/evidence docs/superpowers/execution-units.yaml docs/superpowers/agent-execution-manifest.yaml docs/superpowers/milestones.md
git commit -m "docs(M4): 补齐非支付验证证据台账"
```

### 任务 5：ThinkPad 隔离验证和图谱复审

**文件：**
- 不新增生产代码文件；更新任务 4 的证据文件和结果 JSON。

- [ ] **步骤 1：上传当前提交到 ThinkPad 隔离目录**

使用 `git archive HEAD` 传输到唯一临时目录，设置 `PATH=/usr/local/go/bin:$PATH`，不复用项目目录，不读取或写入已有服务配置。

- [ ] **步骤 2：运行 M4 定向、Race、Vet 和全仓测试**

```bash
cd backend
go test ./tests/integration -run '^TestM4SQL.*$' -count=1
go test ./internal/order ./internal/nativeattestation ./internal/platform/httpx ./internal/platform/providers/... ./internal/payment ./internal/fulfillment ./cmd/api ./cmd/worker -count=1
go test -race ./internal/order ./internal/payment -count=1
go vet ./cmd/api ./cmd/worker ./internal/fulfillment ./internal/nativeattestation ./internal/order ./internal/payment ./internal/platform/httpx ./internal/platform/providers/...
go test ./... -count=1
```

所有命令都记录退出码；测试结束后确认本次容器、网络、卷和临时目录已删除。

- [ ] **步骤 3：重新索引并执行图谱查询**

使用 codebase-memory 对最新 worktree 执行一次完整索引，然后查询：

- M4 测试函数到 `NewSQLInventoryRepository`、`RunSQLExpiryOnce`、`NewSQLWebhookService`、`NewSQLRefundService`、`NewSQLService` 的调用/覆盖关系；
- `cmd/worker` 到 expiry/refund reconciliation loop 的调用关系；
- M4 路由到 SQL service 的跨层边关系。

结果写入 T05 evidence，若发现真实缺口，先修复再重复任务 5。

- [ ] **步骤 4：提交 ThinkPad 证据**

```bash
git add docs/evidence/T05.md docs/evidence/U017.md docs/evidence/U017A.md docs/evidence/U018.md docs/evidence/U019.md docs/evidence/U020.md docs/evidence/U021.md docs/evidence/results
git commit -m "docs(M4): 记录 ThinkPad 隔离验证结果"
```

### 任务 6：合并主线并推送

**文件：**
- 仅合并已验证的 `feature/m4-nonpayment-closeout` 提交。

- [ ] **步骤 1：验证分支工作区和提交范围**

```bash
git status --short --branch
git diff main...HEAD --stat
git log --oneline main..HEAD
```

预期：只包含本计划文件和 M4 集成测试/证据变更。

- [ ] **步骤 2：合并到 main**

在主工作区确认没有未提交变更后执行：

```bash
git fetch --prune origin
git switch main
git pull --ff-only origin main
git merge --no-ff feature/m4-nonpayment-closeout -m "merge: 收口 M4 非支付验证"
```

- [ ] **步骤 3：在合并提交上做最小本地检查**

```bash
git diff --check
git status --short --branch
git log -1 --oneline --decorate
```

- [ ] **步骤 4：推送并核对远端**

```bash
git push origin main
git fetch origin main
test "$(git rev-parse HEAD)" = "$(git rev-parse origin/main)"
```

预期：远端 `origin/main` 与本地合并提交 SHA 完全一致。

## 计划自检

- 规格中的 SQL 库存、过期、履约、原生证明、Webhook、退款和证据台账均有对应任务。
- 真实 Stripe、Tax、在线 Webhook、PaymentSheet、App Attest/Play Integrity 明确列为未执行，不会由 fake 测试代替。
- 所有代码行为变更先写失败测试，再实现最小测试夹具；如果现有生产代码已经满足行为，不新增生产抽象。
- ThinkPad 验证使用独立归档目录和临时资源，清理结果进入证据。
- 任务 6 只在任务 5 的远端/ThinkPad 证据完成后执行合并和推送。

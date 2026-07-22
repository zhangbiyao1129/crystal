# AURA 全量产品实现计划

> **面向 AI 代理的工作者：** 必需子技能：使用 `subagent-driven-development` 或 `executing-plans` 逐任务实现此计划。步骤使用复选框跟踪进度。

**目标：** 在不替换现有 Web 展示页的前提下，交付 Go 电商 API、Expo 双端 App、支付履约链路和可恢复的 Docker 部署。

**架构：** 单一 Go 代码库按领域模块组织，API 与 Worker 是同一镜像的两个命令；PostgreSQL 是交易事实来源，OpenAPI 是客户端契约。Stripe、Clerk、R2、Resend 均经 provider 边界访问。

**技术栈：** Go、chi、PostgreSQL、pgx、sqlc、goose、OpenAPI、Expo React Native、Clerk、Stripe、Docker Compose、Caddy。

---

## 自驱执行入口

执行者先读取：

1. `docs/archive/2026-07-19-prototype/specs/2026-07-14-aura-full-product-design.md`
2. `docs/superpowers/agent-execution-manifest.yaml`
3. `docs/superpowers/toolchain.md`
4. `docs/superpowers/data-dictionary.md`
5. `docs/superpowers/contracts/api-contract.md`
6. `docs/superpowers/templates/evidence.md`
7. 本计划中对应任务
8. `docs/superpowers/contracts/openapi.yaml`
9. `docs/superpowers/contracts/schema-contract.sql`
10. `docs/superpowers/contracts/checkout-state-machine.md`
11. `docs/superpowers/mobile-and-admin-acceptance.md`
12. `docs/superpowers/deployment-prerequisites.md`
13. `docs/superpowers/execution-units.yaml`
14. `docs/superpowers/contracts/automation-contract.md`

执行者先运行 `ruby docs/superpowers/scripts/validate-execution-manifest.rb docs/superpowers/agent-execution-manifest.yaml`。`execution-units.yaml` 是唯一原子工作清单：一个 unit 只允许完成一个红-绿-提交循环，文件白名单、依赖、失败测试、实现、绿测和证据均已定义。执行者不得并行修改共享文件；每次只激活一个 unit。每个 unit 的完成证据固定写入 `docs/evidence/<unit-id>.md`，并从模板复制；不得以“已编写代码”或“本地可启动”替代证据。所有 Go 命令均在 `backend/` 目录执行；所有 Docker Compose 命令均从仓库根目录执行。

### 任务依赖图

```text
T01 → T02 → T03 → T04 → T05 → T06 → T07 → T08 → release-gate
 T00 ────────────────────────────────────────┘
```

任何任务只能在其左侧依赖任务的 evidence 文件存在且 manifest 状态为 `complete` 后开始。T00 是外部账号探针：即使它因凭据或开发者配置阻断，T01-T06 仍可离线执行；但 T07 的真实登录验收必须等 T00 完成。所有任务均按红、绿、复核、提交四个阶段完成。

## 文件结构

```text
backend/
  cmd/api/main.go                 # HTTP 进程
  cmd/worker/main.go              # outbox 消费进程
  internal/{auth,catalog,design,cart,order,payment,notification,admin}/
  internal/platform/{db,httpx,providers,observability}/
  db/{migrations,queries}/
  tests/{integration,contract}/
  api/openapi.yaml
  sqlc.yaml
  go.mod
apps/mobile/                      # Expo App
  app/                            # Expo Router 页面
  src/{api,features,auth}/
  package.json
  app.json
infra/{compose,postgres,caddy,backup}/
app/admin/                         # 现有 Web 中的运营后台页面
```

### 阶段 T00：外部依赖与 Expo 标识

执行 U001–U002。下列内容是阶段边界说明，不得代替 atomic unit。

**文件：** 创建 `docs/evidence/T00.md`、`apps/mobile/app.json`、`apps/mobile/.env.example`。后端环境变量示例归 U004，在建立后端骨架时创建 `backend/.env.example`。

- [ ] 列出 Clerk、Stripe、Resend、R2、Apple Developer、Google Cloud、Google Play 的账号、测试环境、回调域名、Bundle ID、Android package name 和当前负责人；缺失项在 `T00.md` 标为 `blocked_external`，不得填入真实凭据。
- [ ] 仅按 `U001` 使用 SDK 52 对应模板初始化 Expo，执行 `npx expo install --fix` 生成 `apps/mobile/package-lock.json`，保留根目录现有 Web 使用的 `pnpm-lock.yaml`，并配置固定 `ios.bundleIdentifier=com.aura.crystal` 与 `android.package=com.aura.crystal`；运行 `cd apps/mobile && node scripts/validate-expo-config.mjs && npm run typecheck && npx expo config --type public`，显式校验两个固定标识符后再输出公开配置，且输出不得包含 secret。不得使用浮动最新版 `create-expo-app` 后再手动降级 Expo。
- [ ] 仅记录 Clerk、Apple/Google、EAS 等原生登录前置 readiness；真实 iOS/Android provider 登录探针延后到 T07 的 U003，在 U022A 提供服务端 probe 写入与 verification API 后执行。
- [ ] 提交：`chore(mobile): add external integration readiness evidence`。

### 阶段 T01：建立可重复的后端骨架

执行 U004–U006。下列内容是阶段边界说明，不得代替 atomic unit。

**文件：** 创建 `backend/go.mod`、`backend/cmd/api/main.go`、`backend/internal/platform/httpx/router.go`、`backend/internal/platform/httpx/health_test.go`、`infra/compose/docker-compose.yml`、`backend/Dockerfile`。

- [ ] 编写 `GET /healthz` 的失败测试：断言 HTTP 200 和 `{ "status": "ok" }`。
- [ ] 运行 `cd backend && go test ./internal/platform/httpx -run TestHealthz`，预期失败：包或 handler 不存在。
- [ ] 实现 chi router、request ID 中间件、JSON 错误格式和 health handler。
- [ ] 运行 `cd backend && go test ./...`，预期通过；运行 `docker compose -f infra/compose/docker-compose.yml up --build`，预期 API 与 Postgres healthcheck 健康。
- [ ] 提交：`feat(backend): add Go API skeleton`。

### 阶段 T02：建立数据库迁移、查询和测试数据库

执行 U007、U008、U009、U008A（严格按 `execution-units.yaml` 的依赖顺序，而非编号顺序）。`schema-contract.sql` 的约束必须逐条迁移和测试；未取得 `admin_bootstrap` 与 `initial_shipping_rate` evidence，T02 不得完成。

**文件：** 创建 `backend/db/migrations/000001_initial.sql`、`backend/db/queries/users.sql`、`backend/sqlc.yaml`、`backend/internal/platform/db/tx.go`、`backend/tests/integration/postgres_test.go`。

- [ ] 先测试：在空 PostgreSQL 容器运行迁移后，`users.clerk_user_id` 重复插入必须失败。
- [ ] 运行该测试，预期失败：迁移或查询不存在。
- [ ] 实现 `users`、`roles`、`audit_logs`，所有时间为 `timestamptz`，公开 ID 为 UUIDv7；用 `sqlc generate` 生成查询代码。
- [ ] 用事务 helper 包装读写，并在测试中验证回滚不会留下数据。
- [ ] 实现仅部署终端可调用的 `bootstrap-admin` 与 `bootstrap-shipping-rate`，严格遵循 `deployment-prerequisites.md`：相同参数可幂等重试，不同既有状态非零退出，并为成功初始化写入 audit_logs。
- [ ] 运行 `cd backend && go test ./tests/integration -run TestMigrations && go vet ./...`，预期通过。
- [ ] 提交：`feat(data): add identity schema and migrations`。

### 阶段 T03：认证、权限与 OpenAPI 契约

执行 U010–U012。`openapi.yaml` 是来源，禁止由 Markdown 表格重新设计接口。

**文件：** 创建 `backend/api/openapi.yaml`、`backend/internal/auth/verifier.go`、`backend/internal/auth/middleware.go`、`backend/internal/auth/middleware_test.go`、`apps/src/api/generated/`。

- [ ] 先测试：缺少 Bearer token 返回 `UNAUTHENTICATED`；非管理员调用管理接口返回 `FORBIDDEN`；固定 JWKS 的有效 Clerk JWT 首次请求原子创建本地 customer、重复请求不重复创建、并发首次请求不返回唯一约束错误，且 `/v1/me` 返回该本地授权主体。
- [ ] 使用固定 JWKS 夹具运行测试，预期失败：middleware 不存在。
- [ ] 实现 JWKS 缓存验证、用户 upsert、角色检查；定义 `/v1/me` 与统一错误 schema。
- [ ] 从 OpenAPI 生成 TypeScript client；在契约测试中调用 `/v1/me` 并校验响应符合 schema。
- [ ] 运行 `cd backend && go test ./...` 与 `cd apps/mobile && npm run typecheck`，预期通过。
- [ ] 提交：`feat(auth): add Clerk verification and API contract`。

### 阶段 T04：商品、设计、报价与购物袋

执行 U013–U016。

**文件：** 创建 `backend/internal/catalog/*`、`backend/internal/design/*`、`backend/internal/cart/*`、对应 SQL 查询、迁移、单元测试和 OpenAPI 路径。

- [ ] 先测试报价：最多三种水晶；停用水晶不可报价；金额以美分整数计算；历史 quote 不受随后价格更新影响。
- [ ] 先测试购物袋授权：用户只能读写自己的设计和购物袋。
- [ ] 实现商品/价格/库存表、`shipping_rates`、设计及其项目、subtotal-only 不可变 design quote、cart/cart_items；运费、税额和总额只在 T05 的 checkout quote 聚合，所有写入口校验所属用户。
- [ ] 运行模块单元测试、PostgreSQL 集成测试和 OpenAPI 契约测试，预期通过。
- [ ] 提交：`feat(commerce): add catalog design quote and cart`。

### 阶段 T05：支付、库存、订单、税费与 Webhook

执行 U017–U021，严格使用 `checkout-state-machine.md`。

**文件：** 创建 `backend/internal/order/*`、`backend/internal/payment/stripe.go`、`backend/internal/payment/webhook_test.go`、`backend/internal/fulfillment/*`、订单/库存/地址/物流/支付迁移、Stripe 事件夹具。

- [ ] 先写失败测试：重复 Webhook 仅产生一笔订单变更；付款成功后库存扣减一次；`payment_intent.payment_failed` 保留订单与预占以允许换卡重试；只有 PaymentIntent 取消与预占过期释放库存；Worker 启动即执行一次并随后每分钟执行 `RunExpiryOnce(ctx)`，重启后不遗留过期预占。
- [ ] 先写失败测试：美国地址的 Stripe Tax 金额写入订单快照；无地址不能创建 PaymentIntent；发货后顾客只能读取自己的 carrier/tracking number；退款必须显式选择库存回补策略，且 `pending_payment`、`cancelled`、`refunded` 订单退款均返回 `INVALID_STATE` 且没有 provider、库存或 Tax 副作用。
- [ ] 实现数据库事务：创建 `shipping_addresses`、`pending_payment` 订单、库存预占、税额快照、PaymentIntent 记录；只由签名校验通过的 Webhook 迁移订单状态。
- [ ] 为创建 PaymentIntent、退款和管理状态修改实现 `Idempotency-Key` 存储与重放结果。
- [ ] 使用 Stripe 测试模式与签名夹具运行成功/失败/重复/乱序回放；运行全量集成测试。
- [ ] 提交：`feat(payment): add idempotent checkout and Stripe webhooks`。

### 阶段 T06：Outbox、通知、图片与管理操作

执行 U022–U024。

**文件：** 创建 `backend/internal/notification/*`、`backend/internal/platform/providers/{email,push,storage}/`、`backend/cmd/worker/main.go`、`backend/internal/admin/*`、`app/admin/{page.tsx,stones/page.tsx,orders/page.tsx,users/page.tsx}`、迁移与测试。

- [ ] 先测试：订单付款事务提交后恰有一个 outbox 任务；事务回滚后无任务；失败任务按退避策略重试。
- [ ] 实现 `FOR UPDATE SKIP LOCKED` 领取、锁租约、有限重试和死信状态；Worker 不监听公网端口。
- [ ] 实现 Resend 邮件、Expo token 登记/Push、R2 签名上传与 HEAD 完成确认；夹具验证外部 provider 失败不回滚已支付订单，未确认或非本人文件不能绑定商品。
- [ ] 实现运营商品/库存/订单/运费操作与管理员审计日志；审计快照只保存脱敏白名单字段，`/admin/audit-logs` 仅 admin 可读并验证敏感字段不返回；改价必须以单一事务关闭旧价格区间并创建新价格，运费必须原子替换唯一有效记录；实现受角色保护的 Web 管理页面，用生成的 OpenAPI client 管理商品图片、商品、运费、录入发货信息、退款并查看审计记录。
- [ ] 运行 Worker 集成测试和管理权限测试，预期通过。
- [ ] 提交：`feat(operations): add outbox notifications storage and admin APIs`。

### 阶段 T07：Expo App 与现有 Web 联调

执行 U025–U027，全部 UI 验收以 `mobile-and-admin-acceptance.md` 为准。

**文件：** 创建 `apps/mobile/app/*`、`apps/mobile/src/features/{auth,design,cart,checkout,orders}/*`、`apps/mobile/src/api/client.ts`；修改现有 `app/page.tsx` 仅使其调用生成的 API client。

- [ ] 先写 App 层测试：未登录进入保存/结账跳登录；报价错误显示服务端 message；重复点击结账复用 idempotency key。
- [ ] 实现 Clerk 原生 Apple/Google 登录、设计器数据同步、购物袋、Stripe PaymentSheet、订单页和 Push token 注册。
- [ ] 使用同一 OpenAPI client 接入 Web 的设计保存与购物袋，保留现有展示布局和本地预览交互；将社区“复刻灵感”明确保留为本地演示数据，隐藏“发布/点赞”入口，直到另有社区规格，禁止显示不可用的持久化承诺。
- [ ] 在 iOS 与 Android development/preview 真机构建分别完成登录、保存、测试支付、订单刷新和 Push 收件确认；模拟器仅可用于开发调试，不得作为验收证据；记录非敏感截图及失败日志。
- [ ] 提交：`feat(app): connect mobile and web commerce flows`。

### 阶段 T08：部署、备份、观测与最终验收

执行 U028–U030。外部账户/服务器缺失时依据 `deployment-prerequisites.md` 标记阻断，禁止虚构上线。

U030、T08 及所有阶段均标记 `complete` 后，才在干净工作区执行一次独立发布判定：`ruby docs/superpowers/scripts/validate-execution-manifest.rb docs/superpowers/agent-execution-manifest.yaml --release`。该命令不是 U030 的绿测，成功也不授权部署；它只证明离线交付门禁已满足。

**文件：** 创建 `infra/compose/docker-compose.prod.yml`、`infra/caddy/Caddyfile`、`infra/backup/{backup.sh,restore-test.sh}`、`.github/workflows/ci.yml`、`docs/runbooks/{deploy,rollback,restore}.md`。

- [ ] 先写 Compose 冒烟脚本：从空 volume 启动、执行迁移、等待 healthcheck、请求 `/healthz` 与受保护 endpoint。
- [ ] 实现多阶段 Go 镜像、非 root 用户、资源限制、Caddy TLS、仅内部 PostgreSQL 网络、API/Worker healthcheck。
- [ ] 按 `automation-contract.md` 实现 age 加密备份、SHA-256 sidecar、30 天保留与空实例恢复；恢复脚本必须校验迁移版本、订单数量和订单总额，并在失败时清理 restore Compose 服务。
- [ ] CI 依次执行格式化、静态检查、单元测试、PostgreSQL 集成测试、OpenAPI 生成无差异、镜像构建与 Compose 冒烟。
- [ ] 执行最终验收：双端真实登录、Stripe Webhook 回放、订单邮件/Push、备份恢复、容器重启恢复；保存证据。
- [ ] 提交：`chore(ops): add deploy rollback and recovery verification`。

## 执行顺序与门禁

T01–T03 完成后才允许 App 请求后端；T04 完成后才创建支付；T05 完成后才启用支付 UI；T06 完成后才启用通知；T08 全部通过且用户授权后才可使用生产凭据。

禁止跳过：失败测试、Stripe 重复 Webhook 回放、数据库恢复演练、iOS/Android 各一次真机联调。

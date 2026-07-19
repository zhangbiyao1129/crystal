# AURA Crystal

AURA Crystal 是面向美国市场的个性化水晶手串定制产品，覆盖 Web 商城、
Expo iOS/Android 客户端、Go API、运营后台、订单支付、通知、部署与恢复演练。

项目目标不是展示页，而是交付“登录、定制、报价、下单、付款、履约、售后”的完整闭环。

## 当前进度

状态快照：2026-07-19。

| 项目 | 状态 |
|---|---|
| Execution Unit | 16 / 33 `complete`，2 个 `planned`，15 个 `blocked_external` |
| 高层任务 | T00-T04 已完成；T05-T06 受外部资源阻断；T07-T08 待正式收口 |
| 已完成主线 | M1-M3：运行基础、数据库、认证、商品设计、报价与购物车 |
| 已验证能力 | M4-M7 的非支付代码路径、Worker、后台、Web/移动端、生产 Compose、备份恢复与交付门禁 |
| 尚缺外部验收 | Stripe/税费、R2、Resend、Expo Push、真机证明、EAS、正式 CI runner、告警与生产环境 |
| 部署边界 | 已在 ThinkPad 隔离环境完成生产 Compose 演练；尚未执行真实生产部署 |

`blocked_external` 不等于代码未实现，表示真实 Provider、真机、生产资源或独立
completion reviewer 尚未满足，不能将对应单元标记为正式完成。

进度与证据入口：

- [当前工作状态](docs/当前工作状态-2026-07-19.md)
- [开发里程碑](docs/superpowers/milestones.md)
- [执行清单](docs/superpowers/execution-units.yaml)
- [任务与发布门禁](docs/superpowers/agent-execution-manifest.yaml)
- [验证证据](docs/evidence)

## 已有能力

- 顾客端：水晶选择、个性化设计、服务端报价、购物车、订单与履约信息。
- 身份权限：Clerk JWT、本地用户映射、`customer < operator < admin` 权限层级。
- 交易链路：库存预占、订单状态机、Stripe Webhook、退款、幂等与竞态保护。
- 文件通知：受约束上传、事务型 Outbox、邮件/Push Provider 接口、重试与死信。
- 运营后台：用户角色、商品、价格、运费、订单状态、发货、退款与审计。
- 移动端：Expo Router、登录状态桥、设计与订单流程、设备证明和 Push token。
- 交付能力：Docker Compose、Caddy、迁移、Worker、健康检查、备份恢复、CI 和 Runbook。

## 技术架构

```text
Web / Expo App
      |
      | HTTPS + Bearer Token
      v
Caddy ---> Go API ---> PostgreSQL
                    |-> Clerk / Stripe / R2
                    `-> outbox_jobs <--- Go Worker ---> Resend / Expo Push
```

核心技术：

- Web：vinext、React、TypeScript、Cloudflare Sites。
- Mobile：Expo SDK 52、React Native、Expo Router。
- Backend：Go 1.24、chi、pgx、PostgreSQL 16。
- Contract：OpenAPI 3.1、固定版本 TypeScript client、Prism fixture 回放。
- Delivery：Docker Compose、Caddy、GitHub Actions、加密备份与恢复演练。

## 目录结构

| 路径 | 职责 |
|---|---|
| `app/` | Web 商城和运营后台 |
| `apps/mobile/` | Expo iOS/Android 客户端 |
| `apps/src/api/generated/` | OpenAPI 生成的 Web/Mobile 共享客户端 |
| `backend/cmd/` | API、Worker 和 bootstrap 入口 |
| `backend/internal/` | 业务模块、Provider 与平台基础设施 |
| `backend/db/` | PostgreSQL migration 与 sqlc 查询 |
| `infra/` | Compose、Caddy、备份和可观测性脚本 |
| `scripts/` | CI、契约、授权和集成验证入口 |
| `docs/superpowers/` | 产品规格、执行清单、里程碑和机器门禁 |
| `docs/evidence/` | Execution Unit 与阶段证据 |
| `docs/runbooks/` | 部署、回滚、恢复和故障处理 |

## 环境要求

固定版本与安装边界见 [工具链文档](docs/superpowers/toolchain.md)。

- Node.js `22.13.0`
- pnpm `10.x`，仅用于仓库根 Web
- npm，仅用于 `apps/mobile/`
- Go `1.24.0`
- PostgreSQL `16`
- Docker Engine `27` 与 Docker Compose v2

根目录以 `pnpm-lock.yaml` 为准，不更新遗留的 `package-lock.json`；不要在
`apps/mobile/` 生成 `pnpm-lock.yaml`。

## 本地开发

### Web

```bash
pnpm install --frozen-lockfile
pnpm dev
```

### Go API

API 需要 PostgreSQL 和 `backend/.env.example` 中声明的环境变量。真实凭据只通过
安全环境注入，不提交 `.env`。

```bash
cd backend
go mod download
go run ./cmd/api
```

### Mobile

```bash
cd apps/mobile
npm ci
npm run start
```

## OpenAI Sites 身份兼容

`app/chatgpt-auth.ts` 提供可选的 ChatGPT 登录辅助函数：

- `getChatGPTUser()`：读取可选登录用户。
- `requireChatGPTUser(returnTo)`：保护依赖服务器身份的页面。
- `chatGPTSignInPath(returnTo)` / `chatGPTSignOutPath(returnTo)`：生成登录与退出路径。

OpenAI Sites 可能注入 `oai-authenticated-user-email`，以及经过百分号编码的可选全名
Header。全名缺失时必须回退到邮箱。`/signin-with-chatgpt`、
`/signout-with-chatgpt` 和 `/callback` 由托管平台保留，应用不得实现同名路由。
SIWC 只证明用户身份，不证明 Workspace 成员资格；成员限制仍需托管访问策略或服务端
allowlist。

## 验证命令

```bash
# Web
pnpm build
pnpm test
pnpm lint

# Backend
cd backend
go test ./... -count=1
go vet ./...

# Mobile
cd apps/mobile
npm test -- --runInBand
npm run lint
npm run typecheck
```

契约与交付门禁：

```bash
scripts/check-openapi-generated.sh
scripts/verify-openapi-mock.sh backend/api/openapi.yaml
scripts/validate-ci-workflow.sh .github/workflows/ci.yml
scripts/validate-runbooks.sh docs/runbooks
scripts/authorization-audit.sh
```

本地验证可用于开发反馈，但服务器集成测试的最终结论必须来自 ThinkPad 隔离环境，
并保留实际命令、退出码和证据。

## 契约与生成代码

- 规格契约以 `docs/superpowers/contracts/` 为设计事实源。
- 可执行 API 输入固定为 `backend/api/openapi.yaml`。
- `apps/src/api/generated/` 由固定版本 OpenAPI Generator 生成，不手工修改。
- 数据库 migration 只追加，不改写已交付 migration。
- 金额统一使用 USD 美分整数；公开业务 ID 使用 UUIDv7。

## 部署

真实部署前先阅读：

- [发布前置条件](docs/superpowers/deployment-prerequisites.md)
- [部署 Runbook](docs/runbooks/deploy.md)
- [回滚 Runbook](docs/runbooks/rollback.md)
- [恢复 Runbook](docs/runbooks/restore.md)
- [故障处理 Runbook](docs/runbooks/incident.md)

部署、迁移、DNS 修改、生产 bootstrap、退款和商店提交都需要负责人明确授权。
生产密钥不得写入仓库、命令行、日志或文档。

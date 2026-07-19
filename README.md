# AURA Crystal

AURA Crystal 是面向美国市场的个性化水晶手串产品原型，包含 Web 商城、运营后台、
Expo 移动端、Go API、PostgreSQL、异步 Worker 和容器化测试环境。

## 当前状态

初版原型已完成，并已部署到 ThinkPad 隔离测试环境。

| 范围 | 当前状态 |
|---|---|
| Web 商城 | 可构建、可渲染，支持设计保存与商业流程客户端 |
| 运营后台 | 已提供总览、订单、石材、用户和物流页面 |
| Go API | 已覆盖认证、商品、设计、购物车、订单、后台和健康检查 |
| Worker | 已具备 Outbox、重试和死信处理基础 |
| PostgreSQL | migration、事务、幂等、库存和审计链路已实现 |
| Expo App | 登录、设计、购物袋、订单、Push 与 attestation 基础已接入 |
| 测试部署 | Frontend、API、Worker、PostgreSQL、Caddy 已在 ThinkPad 运行 |

当前仍属于**原型测试环境**：

- 后台部分页面仍使用演示数据或本地交互，尚未全部接入真实管理 API。
- Stripe、Stripe Tax、R2、Resend、Expo Push 和真机证明仍需要外部测试资源。
- `18443` 使用 Caddy 内部测试证书，浏览器验收优先使用 HTTP。
- 尚未执行正式生产部署。

## 当前测试入口

截至 2026-07-19，ThinkPad 测试环境入口为：

- Web 后台：`http://192.168.188.20:13000/admin`
- Web 首页：`http://192.168.188.20:13000/`
- API：`http://192.168.188.20:18080`
- Readiness：`http://192.168.188.20:18080/readyz`

完整部署和重建步骤见 [测试环境部署手册](docs/deployment.md)。

## 系统结构

```text
Web / Expo App
      |
      v
Go API ----> PostgreSQL
   |
   +-------> 外部 Provider（测试资源就绪后启用）
   |
   `-------> outbox_jobs <---- Go Worker

Caddy 提供 API 的 HTTP/HTTPS 测试入口
Frontend 容器独立提供 Web 商城和运营后台
```

## 目录

| 路径 | 内容 |
|---|---|
| `app/` | Web 商城与运营后台 |
| `apps/mobile/` | Expo iOS/Android 客户端 |
| `apps/src/api/generated/` | OpenAPI 生成客户端，禁止手工修改 |
| `backend/cmd/` | API、Worker 与 bootstrap 入口 |
| `backend/internal/` | Go 业务模块与 Provider 接口 |
| `backend/db/` | PostgreSQL migration 与查询 |
| `infra/` | Compose、Caddy、备份和可观测性 |
| `scripts/` | CI、契约、授权与集成验证脚本 |
| `docs/` | 文档入口、部署手册、Runbook、契约和历史归档 |

文档分类见 [文档索引](docs/README.md)。

## 本地运行

### Web

```bash
pnpm install --frozen-lockfile
pnpm dev
```

生产构建：

```bash
pnpm build
pnpm test
pnpm lint
```

### Backend

API 需要 PostgreSQL 和 `backend/.env.example` 中声明的环境变量。真实凭据不得提交。

```bash
cd backend
go mod download
go run ./cmd/api
```

验证：

```bash
cd backend
go test ./... -count=1
go vet ./...
```

本机没有 Docker 时，依赖 PostgreSQL/Docker 的集成测试必须在 ThinkPad 隔离环境执行。

### Mobile

```bash
cd apps/mobile
npm ci
npm run start
```

验证：

```bash
npm test -- --runInBand
npm run lint
npm run typecheck
```

## 契约和数据规则

- 可执行 API 契约：`backend/api/openapi.yaml`
- 设计契约：`docs/superpowers/contracts/`
- 生成客户端：`apps/src/api/generated/`
- 已交付 migration 只追加，不改写。
- 金额使用 USD 美分整数。
- 对外业务 ID 使用 UUIDv7。
- API 是业务数据的唯一可信写入口。

## 文档入口

- [文档索引](docs/README.md)
- [测试环境部署手册](docs/deployment.md)
- [生产发布 Runbook](docs/runbooks/deploy.md)
- [回滚 Runbook](docs/runbooks/rollback.md)
- [恢复 Runbook](docs/runbooks/restore.md)
- [故障处理 Runbook](docs/runbooks/incident.md)
- [当前里程碑](docs/superpowers/milestones.md)
- [原型阶段归档](docs/archive/2026-07-19-prototype/README.md)

## 安全边界

- 密码、Token、私钥、Cookie 和 Webhook secret 不进入代码、文档、日志或 Git。
- 测试环境与生产环境必须使用不同的凭据、数据库和 Compose project。
- 未经明确授权，不执行生产部署、迁移、退款、DNS 修改或商店提交。
- ThinkPad 测试环境不得执行 `down`、`rm`、`volume prune` 或 `system prune`。

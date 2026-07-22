# AURA Crystal 项目规则

本文件只声明项目特例。通用沟通、安全、Git、TDD 和审查规则继承全局 `AGENTS.md`。

## 开始前

1. 阅读 `README.md` 和 `docs/README.md`。
2. 部署、回滚、恢复或故障处理前，阅读 `docs/deployment.md` 与 `docs/runbooks/`。
3. 涉及 API、数据库、订单状态或交付门禁时，读取对应契约和机器台账，不从归档文档推断当前状态。

## 活动事实源

- API：`backend/api/openapi.yaml`
- 数据约束：`docs/superpowers/contracts/schema-contract.sql`
- 订单状态机：`docs/superpowers/contracts/checkout-state-machine.md`
- 执行台账：`docs/superpowers/execution-units.yaml`
- 发布门禁：`docs/superpowers/agent-execution-manifest.yaml`
- 工具版本：`docs/superpowers/toolchain.md`
- 管理视图：`docs/superpowers/milestones.md`
- 验证证据：`docs/evidence/`

`docs/archive/` 是历史记录，只用于追溯。历史计划、规格或状态与当前代码冲突时，以活动事实源、测试和运行时证据为准。

## 目录边界

- `app/`：Web 商城与运营后台。
- `apps/mobile/`：Expo iOS/Android 客户端。
- `apps/src/api/generated/`：生成客户端，禁止手工修改。
- `backend/cmd/`：API、Worker 与 bootstrap 入口。
- `backend/internal/`：Go 业务模块和 Provider 接口。
- `backend/db/`：migration 与查询。
- `infra/`：Compose、Caddy、备份和可观测性。
- `docs/evidence/`：机器门禁依赖路径，不移动、不伪造。

## 不可破坏规则

- OpenAPI 变更后重新生成共享客户端，并运行 `scripts/check-openapi-generated.sh`。
- 已交付 migration 只追加，不改写。
- 金额使用 USD 美分整数；对外业务 ID 使用 UUIDv7。
- API 是业务数据的唯一可信写入口。
- Provider、真机或外部资源未验证时，明确标记为未覆盖，不写成已完成。

## 包管理

- 根 Web 使用 pnpm 和 `pnpm-lock.yaml`。
- `apps/mobile/` 使用 npm 和该目录的 `package-lock.json`。
- 不跨工作区生成或更新另一种 lockfile。
- 固定版本以 `docs/superpowers/toolchain.md` 为准。

## 验证矩阵

所有完整测试和最终验收统一在 ThinkPad 隔离测试环境执行。本地仅用于代码修改、静态分析、格式检查和针对性单元排查；本地结果不得代替 ThinkPad 全量测试，也不得据此宣称任务验证通过。

执行全量测试前，必须先通过 `ssh thinkpad` 确认目标主机和工作目录，只使用本项目明确归属的隔离资源。测试命令、退出状态和失败摘要必须如实记录。

Web：

```bash
pnpm build
pnpm test
pnpm lint
```

Backend：

```bash
cd backend
go test ./... -count=1
go vet ./...
```

Mobile：

```bash
cd apps/mobile
npm test -- --runInBand
npm run lint
npm run typecheck
```

文档、契约或交付：

```bash
ruby scripts/test_u029_contract.rb
scripts/validate-runbooks.sh docs/runbooks
scripts/check-openapi-generated.sh
scripts/authorization-audit.sh
ruby docs/superpowers/scripts/validate-yaml-unique-keys.rb \
  docs/superpowers/agent-execution-manifest.yaml \
  docs/superpowers/execution-units.yaml \
  docs/superpowers/contracts/openapi.yaml
```

不得因为本机缺少 Docker、PostgreSQL 或依赖构建权限而跳过全量验证；此类验证直接转移到 ThinkPad 隔离环境执行。

## ThinkPad 测试环境

- 部署手册：`docs/deployment.md`
- SSH：`thinkpad`
- 目录：`/root/aura-staging-20260719-01`
- Compose project：`aura-staging`
- Frontend：`13000`
- API HTTP：`18080`
- API HTTPS：`18443`

只操作 `aura-staging` 资源。不得停止、删除或覆盖其他项目，不执行 `down`、`rm`、`volume prune` 或 `system prune`。

## 安全

- 真实凭据只通过服务器本地密钥文件或受管环境注入。
- 密码、Token、私钥、Cookie、Webhook secret 和完整用户敏感数据不得进入回复、命令输出、文档、日志或 Git。
- 部署、迁移、bootstrap、退款、DNS 修改和生产重启必须有明确授权。
- 故障排查或处理记录使用中文标题，报告人为张碧垚。

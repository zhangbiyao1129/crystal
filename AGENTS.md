# AURA Crystal 项目协作规则

本文件只声明 AURA Crystal 的项目特例；通用沟通、安全、Git、TDD 和审查规则继承
上级全局 `AGENTS.md`。

## 开始工作前

1. 先阅读 `README.md`、`docs/当前工作状态-2026-07-19.md` 和相关模块现有实现。
2. 涉及里程碑或状态时，读取 `docs/superpowers/execution-units.yaml` 与
   `docs/superpowers/agent-execution-manifest.yaml`，不要仅凭提交信息判断完成度。
3. 涉及工具版本时读取 `docs/superpowers/toolchain.md`。
4. 涉及部署、迁移、恢复或故障处理时，先读取 `docs/runbooks/` 对应 Runbook。

## 项目事实来源

- 产品范围：`docs/superpowers/specs/2026-07-14-aura-full-product-design.md`
- API 设计契约：`docs/superpowers/contracts/openapi.yaml`
- 可执行 API 契约：`backend/api/openapi.yaml`
- 数据约束：`docs/superpowers/contracts/schema-contract.sql`
- 订单状态机：`docs/superpowers/contracts/checkout-state-machine.md`
- 执行单元与状态：`docs/superpowers/execution-units.yaml`
- 任务、证据与发布门禁：`docs/superpowers/agent-execution-manifest.yaml`
- 管理进度视图：`docs/superpowers/milestones.md`

文档冲突时，不自行选择更方便的版本；先按上述事实来源对齐并说明冲突。

## 代码边界

- `app/`：Web 商城和运营后台。
- `apps/mobile/`：Expo iOS/Android 客户端。
- `backend/cmd/`：API、Worker、bootstrap 入口。
- `backend/internal/`：Go 业务模块与 Provider。
- `backend/db/`：migration 和 sqlc 查询。
- `infra/`：Compose、Caddy、备份和可观测性。
- `apps/src/api/generated/`：固定生成器产物，禁止手工编辑。

修改 OpenAPI 时，先更新设计契约和 `backend/api/openapi.yaml`，再重新生成共享客户端
与 fixture，并运行 `scripts/check-openapi-generated.sh`。

已交付 migration 只追加，不改写；金额使用 USD 美分整数，公开业务 ID 使用 UUIDv7。

## 包管理与版本

- 仓库根只使用 pnpm 和已提交的 `pnpm-lock.yaml`。
- `apps/mobile/` 只使用 npm、`npm ci` 和该目录的 `package-lock.json`。
- 不跨工作区生成或更新另一种 lockfile。
- Go 版本固定为 `1.24.0`；Node.js 固定为 `22.13.0`。
- 依赖或工具版本变更必须同步 `docs/superpowers/toolchain.md` 和对应证据。

## 测试环境

- 本地可做代码修改、静态分析、单元测试试验和临时环境验证。
- 服务器集成测试的最终依据只能来自 ThinkPad 隔离环境。
- ThinkPad 测试必须使用独立 Compose project、容器、网络、卷、端口和测试数据。
- 不得停止、重启、覆盖或删除 ThinkPad 上现有服务和数据。
- 不得对现有项目执行 `down`、`rm`、`volume prune` 或 `system prune`。
- 无法确认资源归属、端口边界或清理范围时，停止操作并报告。

## 验证矩阵

Web 修改至少运行与改动匹配的命令：

```bash
pnpm build
pnpm test
pnpm lint
```

Go 修改至少运行：

```bash
cd backend
go test ./... -count=1
go vet ./...
```

移动端修改至少运行：

```bash
cd apps/mobile
npm test -- --runInBand
npm run lint
npm run typecheck
```

契约、CI、Runbook 或交付修改按需运行：

```bash
scripts/check-openapi-generated.sh
scripts/verify-openapi-mock.sh backend/api/openapi.yaml
scripts/validate-ci-workflow.sh .github/workflows/ci.yml
scripts/validate-runbooks.sh docs/runbooks
scripts/authorization-audit.sh
ruby docs/superpowers/scripts/validate-yaml-unique-keys.rb \
  docs/superpowers/agent-execution-manifest.yaml \
  docs/superpowers/execution-units.yaml \
  docs/superpowers/contracts/openapi.yaml
```

本地通过不得表述为 ThinkPad 集成测试通过；未运行、缺凭据或受外部资源阻断时必须
明确标注验证边界。

## 进度与证据

- Execution Unit 只有满足 manifest 的证据、提交锚点和 reviewer 条件后才能标记
  `complete`。
- Provider、真机、生产资源或独立 reviewer 缺失时使用 `blocked_external`，不得伪造
  完成证据。
- 每次变更状态时同步 execution units、manifest、evidence 和
  `docs/superpowers/milestones.md`。
- 故障排查或处理记录使用中文标题，报告人为张碧垚。

## 部署与安全

- 生产部署、数据库迁移、DNS 修改、bootstrap、退款、商店提交和线上重启均需负责人
  明确授权。
- 操作前确认目标服务器、commit 或镜像 digest、备份、维护窗口和回滚入口。
- 隔离演练使用 `infra/observability/production-acceptance-test.sh`，不得复用现有生产
  Compose project。
- 真实凭据只通过受管密钥或既有安全注入机制提供。
- 密码、Token、私钥、Webhook secret、Cookie 和完整用户敏感数据不得进入代码、
  日志、证据、文档、提交或回复。
- 仓库中的 `.env.example` 和 `production.env.example` 只保留变量名与占位值。

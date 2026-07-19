# AURA 部署 Runbook

报告人：张碧垚

## 目标

在不使用本地开发数据库、不写入生产密钥的前提下，完成版本构建、隔离验收和受控发布。真实发布必须由负责人确认目标环境、镜像版本、数据库备份和维护窗口。

## 前置条件

- 工作区干净，目标 commit 已通过 CI。
- `infra/compose/docker-compose.prod.yml` 已完成隔离验收。
- 生产密钥由受管密钥系统注入，命令行和日志不得显示明文。
- 已完成加密备份并验证 SHA-256 sidecar。
- 记录当前镜像 digest、数据库版本和回滚目标。

## 发布步骤

1. 运行仓库门禁：

   ```bash
   scripts/validate-ci-workflow.sh .github/workflows/ci.yml
   scripts/validate-runbooks.sh docs/runbooks
   scripts/authorization-audit.sh
   ```

2. 在隔离环境运行：

   ```bash
   infra/observability/production-acceptance-test.sh
   ```

3. 首次初始化仅在负责人确认后执行 bootstrap profile。管理员和运费参数必须通过受管环境变量注入：

   ```bash
   docker compose --profile bootstrap \
     --env-file infra/compose/production.env \
     -f infra/compose/docker-compose.prod.yml run --rm bootstrap-admin
   docker compose --profile bootstrap \
     --env-file infra/compose/production.env \
     -f infra/compose/docker-compose.prod.yml run --rm bootstrap-shipping-rate
   ```

4. 经负责人确认后，在目标服务器拉取已批准的镜像 digest，使用生产环境变量启动 Compose。不得在未确认的服务器执行部署、迁移或重启。

## 验证

- `/healthz` 返回 200。
- `/readyz` 返回 200，迁移服务成功退出。
- 公网 `/metrics` 返回 404，内部网络可抓取指标。
- API、Worker、PostgreSQL 和 Caddy healthy。
- 核对错误率、outbox、Webhook、备份时间和磁盘告警。
- 验证失败时停止流量切换，执行 [回滚 Runbook](rollback.md)。

# AURA 生产部署 Runbook

报告人：张碧垚

## 目标

在负责人确认目标环境、版本、备份、维护窗口和回滚入口后，执行生产类发布。

ThinkPad 初版测试环境使用独立手册：
[AURA ThinkPad 测试环境部署手册](../deployment.md)。

## 前置条件

- 工作区干净，目标 commit 已通过 CI 和独立验收。
- 外部 Provider、域名、镜像仓库、告警和受管密钥已准备。
- PostgreSQL 已完成加密备份和恢复校验。
- 已记录当前镜像 digest、数据库 migration 版本和回滚目标。
- 负责人已明确授权目标服务器、维护窗口和发布范围。
- 生产密钥只通过受管机制注入，不进入命令行历史和日志。

## 发布步骤

1. 运行仓库门禁：

   ```bash
   scripts/validate-ci-workflow.sh .github/workflows/ci.yml
   scripts/validate-runbooks.sh docs/runbooks
   scripts/authorization-audit.sh
   ```

2. 在独立环境运行生产类验收：

   ```bash
   infra/observability/production-acceptance-test.sh
   ```

3. 确认目标镜像 digest 和 migration 计划，不使用浮动、未审核镜像。

4. 首次初始化仅在负责人确认后执行 bootstrap profile。参数通过受管环境注入：

   ```bash
   docker compose --profile bootstrap \
     --env-file infra/compose/production.env \
     -f infra/compose/docker-compose.prod.yml run --rm bootstrap-admin

   docker compose --profile bootstrap \
     --env-file infra/compose/production.env \
     -f infra/compose/docker-compose.prod.yml run --rm bootstrap-shipping-rate
   ```

5. 启动迁移、API、Worker、Frontend、PostgreSQL 和 Caddy。数据库不得对公网开放。

6. 验收完成前不删除上一版镜像、备份和运行日志。

## 验证

- `/healthz` 与 `/readyz` 返回 200。
- migration 服务成功退出。
- API、Frontend、PostgreSQL healthy；Worker 与 Caddy 正常运行。
- 公网 `/metrics` 返回 404，内部监控可抓取指标。
- 抽查登录、商品、订单、库存、后台权限、Webhook 和 Outbox。
- 核对错误率、积压、备份时间、磁盘和 Provider 告警。
- 验证失败时停止流量切换，执行 [回滚 Runbook](rollback.md)。

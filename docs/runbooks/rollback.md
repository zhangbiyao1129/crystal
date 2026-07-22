# AURA 回滚 Runbook

报告人：张碧垚

## 触发条件

- 新版本 `/readyz` 持续失败。
- 错误率、Webhook、outbox 或数据库指标超过发布前基线。
- 数据迁移、支付状态或通知出现不可接受的行为差异。

## 回滚步骤

1. 停止流量切换，不删除当前数据库和备份。
2. 记录失败版本、request_id、trace_id、容器日志和指标时间窗。
3. 将 API、Worker 和 Web 镜像恢复到已记录的上一版 digest。
4. 仅在迁移明确可逆且负责人确认后执行数据库回滚；否则保持数据库现状并使用兼容旧镜像。
5. 对隔离验收项目执行清理：

   ```bash
   docker compose -f infra/compose/docker-compose.prod.yml down -v --remove-orphans
   ```

## 验证

- API、Worker、PostgreSQL 和 Caddy healthy。
- `/healthz`、`/readyz` 返回 200。
- 抽查订单、库存 reservation、outbox 和退款状态没有重复副作用。
- 记录回滚开始、完成时间和仍需处理的事件。

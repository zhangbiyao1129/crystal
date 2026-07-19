# AURA 事故处理 Runbook

报告人：张碧垚

## 分级

- P0：数据损坏、重复扣库存、支付成功后订单丢失或凭据泄露。
- P1：持续 5xx、Webhook/outbox 停滞、通知大面积失败、备份超过 26 小时。
- P2：单用户流程失败、后台操作异常、非关键 provider 降级。

## 排查

1. 固定时间窗、版本、环境和影响范围。
2. 用 `request_id`、`trace_id` 关联 API、数据库事务、outbox 和 Worker。
3. 查看 `/readyz`、内部 `/metrics`、容器状态和磁盘空间。
4. 支付问题只读取脱敏 provider ID，不记录 client secret、Webhook 原文或凭据。
5. 对库存、订单、refund 和 outbox 做只读核对；未经确认不执行修复写入。

## 升级

- P0 立即停止相关写流量并通知负责人。
- P1 在确认影响后执行回滚或 provider 降级。
- 需要恢复数据库时执行 [恢复 Runbook](restore.md)。
- 需要版本回退时执行 [回滚 Runbook](rollback.md)。

## 复盘

- 记录根因、影响、发现时间、恢复时间和证据。
- 补回归测试、监控和 Runbook，禁止仅修改告警阈值掩盖问题。
- 复核是否存在重复库存、支付、退款或通知副作用。

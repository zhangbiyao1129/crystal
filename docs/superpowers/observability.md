# AURA 生产可观测性契约

## 日志

API 与 Worker 必须向标准输出写单行 JSON。公共字段为 `timestamp`、`level`、`service`、`environment`、`request_id`、`trace_id`、`operation`、`duration_ms`、`outcome`、`error_code`。HTTP 日志还要记录 `method`、路由模板、状态码；Worker 日志还要记录 `job_id`、`topic`、`attempt`；provider 日志只记录 provider、外部对象的非敏感 ID 和结果。

禁止记录 Bearer token、Cookie、Stripe `client_secret`、Webhook 原始负载、Push token、完整地址、电话、邮箱正文、上传 URL 和任何凭据。地址只允许记录国家、州和不可逆哈希；用户只记录公开 UUID。`audit_logs.before/after` 同样不得保存收件人、地址、邮编、电话、邮箱、token、client secret 或预签名 URL，只能保存脱敏的白名单业务字段；审计列表仅 admin 可读，默认保留 90 天后由 T08 清理任务删除。API 必须接受或生成 `request_id`，写入响应 Envelope，并将同一 `trace_id` 传入数据库事务、outbox payload 和 Worker 日志。

## 健康检查

- `GET /healthz`：仅表示进程存活，不访问外部依赖。
- `GET /readyz`：验证 PostgreSQL 可连接且迁移版本等于镜像声明版本；API 不因 Clerk、Stripe、R2、Resend 或 Expo Push 短暂不可用而退出就绪，Worker 还必须验证能够领取 outbox lease。
- Caddy 仅将流量转发给通过 readiness 的 API；Compose healthcheck 使用 `/readyz`。

## 指标与告警

API 与 Worker 在内部网络暴露 Prometheus 格式的 `/metrics`，不得由 Caddy 公网转发。至少包含：

- HTTP 请求数、延迟和按路由模板/状态码聚合的错误数；
- Stripe Webhook 签名失败、处理失败、重复和处理延迟；
- 库存预占冲突与过期释放；
- outbox pending/leased/dead 数量、最老 pending 年龄和重试次数；
- Resend、Expo Push、R2、Stripe Tax、Stripe Payment API 的调用结果与延迟；
- 备份最近成功时间、恢复演练最近成功时间、PostgreSQL 连接数和磁盘可用空间。

生产环境至少配置以下告警，并在部署环境以 `AURA_ALERT_WEBHOOK_URL` 注入通知目标：

| 告警 | 触发条件 | 处理入口 |
|---|---|---|
| API 错误率 | 5 分钟内非预期 5xx > 2% 且至少 20 次请求 | `docs/runbooks/incident.md` |
| Webhook 停滞 | 最老未处理 Stripe 事件 > 5 分钟或连续处理失败 3 次 | `docs/runbooks/incident.md` |
| Outbox 堆积 | 最老 pending > 10 分钟、dead > 0 或 leased 超时 | `docs/runbooks/incident.md` |
| Provider 失败 | 任一 provider 连续失败 5 次 | `docs/runbooks/incident.md` |
| 备份失效 | 距最近成功备份 > 26 小时 | `docs/runbooks/restore.md` |
| 容量风险 | 数据盘可用空间 < 20% | `docs/runbooks/incident.md` |

## 验收

T08 必须在隔离 Compose 环境执行故障注入：拒绝一次 Stripe Webhook 处理、使一个 outbox 任务进入 dead、使备份目标不可写、重启 API/Worker/PostgreSQL。证据必须包含对应指标变化、告警送达测试接收器、request/trace ID 的 API→数据库→outbox→Worker 关联查询、恢复后的 readiness 和未重复扣库存/发通知断言。不得把仅能打开 dashboard 或输出日志当作通过。

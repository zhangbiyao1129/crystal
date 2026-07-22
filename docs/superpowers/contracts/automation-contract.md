# 自动化脚本确定性契约

本文件是 U010 与 U028 自动化的唯一行为来源。所有命令从仓库根目录执行，不得使用绝对本机路径、交互式提示或未声明默认值。Shell 脚本必须以 `#!/usr/bin/env bash` 和 `set -euo pipefail` 开头；Ruby 脚本必须以 `#!/usr/bin/env ruby` 开头，未捕获异常或 `abort` 必须产生非零退出码。

## OpenAPI 生成和 Prism 回放

`scripts/check-openapi-generated.sh` 无参数，固定输入 `backend/api/openapi.yaml`，使用 `openapitools/openapi-generator-cli:v7.12.0` 生成至 `mktemp -d`，输出必须与共享目录 `apps/src/api/generated` 完全一致；Web 和 Expo 都从该目录导入。临时目录使用 EXIT trap 清理；无差异退出 0，差异退出 1，生成器错误原样非零退出。

`scripts/fixtures/openapi-mock/` 必须为 OpenAPI 中每个 HTTP operation（不是仅每条 path）提供至少一个固定成功 fixture；具有业务错误分支的 operation 还必须覆盖 OpenAPI 顶层 `x-operation-error-codes` 为该 operation 和 HTTP 状态列出的每个业务错误码。`scripts/verify-openapi-mock.sh` 只接受 `<openapi-file>`；缺参时向 stderr 输出用法并退出 64。脚本先从 OpenAPI 枚举 operationId，并与 fixture manifest 做集合相等校验，缺失或多余 operation 均退出 1；随后以 Prism 5.12.0 监听 `127.0.0.1:4010`，最多等待 30 秒；超时输出日志并退出 1；就绪后回放全部 fixture，并用 `jq -e` 验证 envelope、状态码、`x-operation-error-codes` 允许的业务错误码和关键字段。脚本必须在 EXIT、INT、TERM 和断言失败时 kill/wait Prism 并删除日志。U010 evidence 记录镜像 digest、Prism 版本、fixture SHA-256、每个 operation 的状态和进程清理结果。

## PostgreSQL 加密备份和空库恢复

`infra/backup/backup.sh` 读取 `DATABASE_URL`、`AURA_BACKUP_DIR`、`AURA_BACKUP_AGE_RECIPIENT` 和可选的 30 天保留期；缺必填变量或目录不存在时退出 64。输出使用 UTC 文件名、age 加密和 SHA-256 sidecar；只有备份和 sidecar 都成功后才删除过期备份。

`infra/backup/restore-test.sh` 显式读取备份文件、age identity、仅限 localhost/127.0.0.1 的恢复数据库 URL、预期迁移版本、订单数和订单总额。它先验证 sidecar，再写入空 Compose volume，断言三项数据，最后无条件清理恢复服务。U028 evidence 不能包含 identity 或任何密钥。

## Compose 测试环境和观测故障注入

`infra/compose/.env.test` 只能保存非敏感测试值。U028 的唯一入口 `infra/observability/production-acceptance-test.sh` 必须生成唯一 `COMPOSE_PROJECT_NAME`，在启动前执行 `down -v --remove-orphans`，通过 EXIT/INT/TERM trap 无条件再次执行同一清理；每次使用全新的匿名/命名 volume，不得复用其他运行的容器、网络或数据库状态。脚本随后检查 `/healthz`、`/readyz` 和内部 `/metrics`，顺序执行备份恢复、审计保留、Webhook 回放、通知端到端、故障注入与容器重启恢复。`infra/observability/audit-log-retention.sh` 无交互运行，读取仅内部网络的 `DATABASE_URL`，删除 `created_at < now() - interval '90 days'` 的 `audit_logs`，输出删除数但不得输出任何快照；缺失变量退出 64。`infra/observability/audit-log-retention-test.sh` 在隔离 Compose PostgreSQL 中插入 90 天前与未满 90 天的脱敏审计行，运行清理后断言仅过期行被删除且可重复执行。`infra/observability/fault-injection-test.sh` 依次注入 Stripe Webhook 失败、outbox dead letter、备份目标不可写和 API/Worker/PostgreSQL 重启，验证告警送达、request/trace ID 可关联、恢复后没有重复扣库存或发通知。

## 原生构建和状态门禁

U003/U026 的原生证据必须来自 development/preview build ID；`BLOCKED` 只能阻止 release，不能成为完成证据。每个 unit 先提交保持 `active` 的 evidence commit（证据与机器结果；该提交内 ledger 的 `evidence_commit` 使用固定哨兵 `PENDING`，避免 Git SHA 自引用），再以唯一单父 completion attestation commit 将 ledger 的 `evidence_commit` 写为其父提交 SHA并更新最终状态和阶段汇总；validator 校验 attestation 第一父提交正是所声明 evidence commit，并校验从 `active_from_commit` 到 completion attestation 的完整范围。

环境变量名可以在 `.env.example` 和本文件出现；真实值只能由受管密钥系统注入。相同命令连续失败 3 次后停止重试，记录非敏感摘要和最小下一步实验。本契约不授权部署、发布或生产凭据使用。

- contract_version: 2
- date: 2026-07-15
- owner: AURA delivery gate

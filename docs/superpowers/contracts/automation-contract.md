# 自动化脚本确定性契约

本文件是 U010 与 U028 脚本的唯一行为来源。脚本从仓库根目录执行，均以 `set -euo pipefail` 开头，不得使用绝对本机路径、交互式提示或未声明默认值。

## OpenAPI 生成和 Prism 回放

`scripts/check-openapi-generated.sh` 无参数，固定输入 `backend/api/openapi.yaml`，使用 `openapitools/openapi-generator-cli:v7.12.0` 生成至 `mktemp -d`，以 `trap 'rm -rf "$tmp"' EXIT` 清理，并以 `diff -ru apps/mobile/src/api/generated "$tmp"` 结束：无差异退出 0，差异退出 1，生成器错误原样非零退出。

`scripts/fixtures/openapi-mock/stones.request.json` 必须逐字为：

```json
{"method":"GET","path":"/v1/stones","status":200,"assertions":[".data.items|type == \"array\"",".request_id|type == \"string\""]}
```

`scripts/verify-openapi-mock.sh` 只接受 `<openapi-file>`；缺参时向 stderr 输出 `usage: scripts/verify-openapi-mock.sh <openapi-file>` 并退出 64。实现固定为：以 `npx @stoplight/prism-cli@5.12.0 mock --host 127.0.0.1 --port 4010 "$1"` 启动 Prism；每秒一次、最多 30 次请求 `http://127.0.0.1:4010/v1/stones` 等待就绪；超时输出 Prism 日志并退出 1；就绪后恰好两次 `curl --fail --silent`，分别用 `jq -e '.data.items|type == "array"'` 与 `jq -e '.request_id|type == "string"'` 断言；用一个 `trap` 在 EXIT、INT、TERM 和断言失败时 kill 并 wait 子进程、删除日志。U010 evidence 记录镜像 digest、Prism 版本、fixture SHA-256、两次 HTTP 状态和 `pgrep -f 'prism-cli.*4010'` 无匹配的退出码 1。

## PostgreSQL 加密备份和空库恢复

`infra/backup/backup.sh` 只读取 `DATABASE_URL`、`AURA_BACKUP_DIR`、`AURA_BACKUP_AGE_RECIPIENT` 和可选 `AURA_BACKUP_RETENTION_DAYS`（默认 30）；缺前三项任一变量或目录不存在时打印变量名并退出 64。输出名固定为 `aura-postgres-v1-$(date -u +%Y%m%dT%H%M%SZ).sql.gz.age`，依次执行 `pg_dump --format=plain --no-owner --no-privileges "$DATABASE_URL" | gzip -9 | age -r "$AURA_BACKUP_AGE_RECIPIENT" -o "$file"` 与 `sha256sum "$file" > "$file.sha256"`。仅两者成功后，才删除严格早于保留期的 `aura-postgres-v1-*.sql.gz.age` 及其 `.sha256`，不得删除其他文件。

`infra/backup/restore-test.sh` 只读取 `AURA_BACKUP_FILE`、`AURA_BACKUP_AGE_IDENTITY_FILE`、`AURA_RESTORE_DATABASE_URL`、`AURA_EXPECTED_MIGRATION_VERSION`、`AURA_EXPECTED_ORDER_COUNT`、`AURA_EXPECTED_ORDER_TOTAL_CENTS`。缺任一项退出 64；先执行 `sha256sum --check "$AURA_BACKUP_FILE.sha256"`，再要求 restore URL 的 host 为 `localhost` 或 `127.0.0.1`，随后解密、解压并以 `psql -v ON_ERROR_STOP=1` 写入由脚本用空 Compose volume 启动的数据库。它必须断言 `goose_db_version.version_id`、`count(*) from orders`、`coalesce(sum(total_cents),0) from orders` 分别等于三个预期变量；任一不等退出 1。无论结果，均运行 `docker compose -f infra/compose/docker-compose.prod.yml down -v` 清理 restore 专用服务。

U028 evidence 记录：备份文件名、sidecar 校验成功、过期样例文件被删且样例外文件仍在、空 volume 创建、三项 SQL 断言和清理后无 restore 服务。年龄身份文件与任何密钥不得进入 evidence。

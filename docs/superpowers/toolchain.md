# AURA 可复现工具链

| 工具 | 固定版本 | 验证命令 | 用途 |
|---|---:|---|---|
| Node.js | 22.13.0 | `node --version` 输出 `v22.13.0` | 现有 Web、Expo、生成客户端 |
| npm | 随 Node 22.13.0 安装 | `npm --version` | 仅使用 `npm ci`，不得混用 pnpm lockfile |
| Go | 1.24.0 | `go version` 包含 `go1.24.0` | API 与 Worker |
| PostgreSQL | 16 | `psql --version` 主版本为 16 | 交易数据库 |
| Docker Engine | 27 | `docker version --format '{{.Server.Version}}'` | 本地/服务器容器运行时 |
| Docker Compose | v2 | `docker compose version` | 编排 |
| sqlc | 1.27.0 | `sqlc version` | SQL 查询代码生成 |
| goose | 3.24.1 | `goose -version` | 数据库迁移 |
| Expo SDK | 52 | `cd apps/mobile && npx expo --version` | iOS/Android 客户端 |
| OpenAPI Generator CLI | 7.12.0 | `npx @openapitools/openapi-generator-cli version` | TypeScript client |
| Prism CLI | 5.12.0 | `npx @stoplight/prism-cli --version` | OpenAPI 契约回放 |

## 初始化命令

```bash
node --version
go version
docker compose version
cd /Users/kanyun/zhangxiuzi/crystal && npm ci
cd backend && go mod download
cd ../apps/mobile && npm ci
```

任一版本不匹配时，执行者将当前任务设为 `blocked_external`，不得以“本机可运行的其他版本”替代。每次构建镜像前，Compose 中的 Go、PostgreSQL 和 Caddy image tag 必须与本文件一致；镜像 digest 写入对应任务的 evidence 文件。

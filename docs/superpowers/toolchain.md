# AURA 可复现工具链

| 工具 | 固定版本 | 验证命令 | 用途 |
|---|---:|---|---|
| Node.js | 22.13.0 | `node --version` 输出 `v22.13.0` | 现有 Web、Expo、生成客户端 |
| npm | 随 Node 22.13.0 安装 | `npm --version` | 仅使用 `npm ci`，不得混用 pnpm lockfile |
| Go | 1.24.0 | `go version` 包含 `go1.24.0` | API 与 Worker |
| PostgreSQL | `postgres:16.13-alpine3.21` | `psql --version` 主版本为 16 | 交易数据库 |
| Docker Engine | 27 | `docker version --format '{{.Server.Version}}'` | 本地/服务器容器运行时 |
| Docker Compose | v2 | `docker compose version` | 编排 |
| sqlc | 1.27.0 | `sqlc version` | SQL 查询代码生成 |
| goose | 3.24.1 | `goose -version` | 数据库迁移 |
| Expo SDK | 52 | `cd apps/mobile && npx expo --version` | iOS/Android 客户端 |
| OpenAPI Generator CLI | `openapitools/openapi-generator-cli:v7.12.0` | `docker run --rm openapitools/openapi-generator-cli:v7.12.0 version` | TypeScript client |
| Prism CLI | `@stoplight/prism-cli@5.12.0` | `npm exec --yes --package=@stoplight/prism-cli@5.12.0 prism -- --version` | OpenAPI 契约回放 |
| Go 构建镜像 | `golang:1.24.0-alpine3.21` | `docker image inspect` | API 与 Worker 编译 |
| 运行时镜像 | `gcr.io/distroless/static-debian12:nonroot` | `docker image inspect` | 非 root Go 运行时 |
| Caddy | `caddy:2.9.1-alpine` | `caddy version` | TLS 反向代理 |

## 初始化命令

```bash
node --version
go version
docker compose version
cd /Users/kanyun/zhangxiuzi/crystal && npm ci
cd backend && go mod download
cd ../apps/mobile && npm ci
```

所有公开 ID 由 Go 应用使用 `github.com/google/uuid@v1.6.0` 的 UUIDv7 API 生成；数据库不生成 UUID。根目录与 `apps/mobile/` 各自只使用提交的 `package-lock.json`；发现 `pnpm-lock.yaml` 时，T00 必须先移除它并在证据中记录，禁止混用包管理器。Expo 初始化必须使用与 SDK 52 对应的模板版本，并立即执行 `npx expo install --fix`；不得先使用浮动最新版模板再手改 `expo`。任一版本不匹配时，执行者将当前任务设为 `blocked_external`，不得以“本机可运行的其他版本”替代。Compose 中的镜像 tag 必须与本文件一致；首次拉取的 digest 写入 T01/T08 evidence，并锁定到生产 Compose。

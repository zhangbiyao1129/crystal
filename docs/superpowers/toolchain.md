# AURA 可复现工具链

| 工具 | 固定版本 | 验证命令 | 用途 |
|---|---:|---|---|
| Node.js | 22.13.0 | `node --version` 输出 `v22.13.0` | 现有 Web、Expo、生成客户端 |
| pnpm | 10.x（由根 `pnpm-lock.yaml` 锁定） | `pnpm --version` | 现有 Web，仅在仓库根使用 |
| npm | 随 Node 22.13.0 安装 | `npm --version` | 仅在 `apps/mobile` 使用 `npm ci` |
| Go | 1.24.0 | `go version` 包含 `go1.24.0` | API 与 Worker |
| PostgreSQL | `postgres:16.13-alpine3.23` | `psql --version` 主版本为 16 | 交易数据库 |
| Docker Engine | 27 | `docker version --format '{{.Server.Version}}'` | 本地/服务器容器运行时 |
| Docker Compose | v2 | `docker compose version` | 编排 |
| sqlc | 1.27.0 | `sqlc version` | SQL 查询代码生成 |
| goose | 3.24.1 | `goose -version` | 数据库迁移 |
| Expo SDK | 52 | `cd apps/mobile && npx expo --version` | iOS/Android 客户端 |
| Clerk Expo | `@clerk/clerk-expo`（由 Expo SDK 52 resolver 首次解析后锁为精确版本） | `cd apps/mobile && npm ls @clerk/clerk-expo --depth=0` | 原生身份 |
| Stripe React Native | `@stripe/stripe-react-native`（由 Expo SDK 52 resolver 首次解析后锁为精确版本） | `cd apps/mobile && npm ls @stripe/stripe-react-native --depth=0` | PaymentSheet |
| Expo Push | `expo-notifications`、`expo-device`、`expo-constants`（由 Expo SDK 52 resolver 首次解析后锁为精确版本） | `cd apps/mobile && npm ls expo-notifications expo-device expo-constants --depth=0` | 获取并登记 Expo Push token |
| OpenAPI Generator CLI | `openapitools/openapi-generator-cli:v7.12.0` | `docker run --rm openapitools/openapi-generator-cli:v7.12.0 version` | TypeScript client |
| Prism CLI | `@stoplight/prism-cli@5.12.0` | `npm exec --yes --package=@stoplight/prism-cli@5.12.0 prism -- --version` | OpenAPI 契约回放 |
| Go 构建镜像 | `golang:1.24.0-alpine3.21` | `docker image inspect` | API 与 Worker 编译 |
| 运行时镜像 | `gcr.io/distroless/static-debian12:nonroot` | `docker image inspect` | 非 root Go 运行时 |
| Caddy | `caddy:2.10-alpine` | `caddy version` | TLS 反向代理 |

## 初始化命令

```bash
node --version
go version
docker compose version || docker-compose version
cd /Users/kanyun/zhangxiuzi/crystal && pnpm install --frozen-lockfile
cd backend && go mod download
cd ../apps/mobile && npm ci
```

根目录 Web 只使用已提交的 `pnpm-lock.yaml` 与 `pnpm install --frozen-lockfile`；`apps/mobile/` 独立使用 `package-lock.json` 与 `npm ci`，两个工作区不得互相生成另一种 lockfile。Expo 初始化必须使用与 SDK 52 对应的模板版本，并立即执行 `npx expo install --fix`；不得先使用浮动最新版模板再手改 `expo`。任一版本不匹配时，执行者将当前任务设为 `blocked_external`，不得以“本机可运行的其他版本”替代。Compose 中的镜像 tag 必须与本文件一致；首次拉取的 digest 写入 T01/T08 evidence，并锁定到生产 Compose。

Clerk 包固定为 `@clerk/clerk-expo`，其 Expo 依赖固定为 `expo-secure-store` 与 `expo-web-browser`；支付包固定为 `@stripe/stripe-react-native`；通知包固定为 `expo-notifications`、`expo-device`、`expo-constants`。首次只能用 `npx expo install --npm <固定包名>` 让 SDK 52 解析兼容版本；随后 `pin-mobile-dependencies.mjs` 必须从 package-lock 读取实际 resolved version，写回 package.json 的无范围版本，并重建 package-lock。之后所有 AI 只能运行 `npm ci`，不得再次解析或升级这些依赖。U025/U026 evidence 必须记录全部精确版本、app.json notification plugin 与 EAS project ID（仅非敏感 ID）以及 package-lock SHA-256。

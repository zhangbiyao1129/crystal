# AURA ThinkPad 测试环境部署手册

报告人：张碧垚

## 适用范围

本文用于初版原型的 ThinkPad 隔离测试环境，不是生产发布手册。

当前环境：

| 项目 | 值 |
|---|---|
| SSH 别名 | `thinkpad` |
| 服务器目录 | `/root/aura-staging-20260719-01` |
| Compose project | `aura-staging` |
| Frontend | `http://192.168.188.20:13000` |
| API HTTP | `http://192.168.188.20:18080` |
| API HTTPS | `https://192.168.188.20:18443` |
| Compose 命令 | `docker-compose` |

`18443` 使用 Caddy 内部测试证书，部分浏览器或 TLS 客户端可能无法建立连接。功能验收
优先使用 `13000` 和 `18080` 的 HTTP 地址。

## 安全和操作边界

- 只操作 Compose project `aura-staging`。
- 不执行 `docker-compose down`、`rm`、`volume prune` 或 `system prune`。
- 不删除 PostgreSQL volume，不覆盖 `.staging-secrets/`。
- 不在命令输出、日志、文档或 Git 中显示密码、Token 或私钥。
- 不使用 `set -x` 执行包含环境变量和密钥的部署命令。
- 本文中的部署不代表生产发布，也不授权使用生产 Provider 凭据。

## 部署前验证

在本地仓库执行：

```bash
git status --short --branch
npm test
ruby infra/observability/test_scripts_contract.rb
cd backend
go test ./... -run '^$' -count=0
go vet ./...
```

依赖 Docker/PostgreSQL 的完整 Go 集成测试应在 ThinkPad 隔离容器中执行。

## 同步代码

从本地仓库根目录同步。不要使用 `--delete`，避免删除服务器本地密钥和测试数据。

```bash
rsync -az \
  --exclude='.git/' \
  --exclude='.env' \
  --exclude='.env.*' \
  --exclude='.staging-secrets/' \
  --exclude='node_modules/' \
  --exclude='dist/' \
  --exclude='.next/' \
  --exclude='.wrangler/' \
  ./ thinkpad:/root/aura-staging-20260719-01/
```

## 加载测试环境

登录服务器：

```bash
ssh thinkpad
cd /root/aura-staging-20260719-01
```

从现有 PostgreSQL 容器读取数据库密码到当前 shell。命令不会打印密码：

```bash
POSTGRES_CONTAINER="$(
  docker ps \
    --filter label=com.docker.compose.project=aura-staging \
    --filter label=com.docker.compose.service=postgres \
    --format '{{.Names}}' |
    head -n 1
)"

test -n "$POSTGRES_CONTAINER"

export POSTGRES_PASSWORD="$(
  docker inspect "$POSTGRES_CONTAINER" \
    --format '{{range .Config.Env}}{{println .}}{{end}}' |
    sed -n 's/^POSTGRES_PASSWORD=//p'
)"

test -n "$POSTGRES_PASSWORD"

export AURA_HTTP_PORT=18080
export AURA_HTTPS_PORT=18443
export AURA_FRONTEND_PORT=13000
export AURA_PUBLIC_HOSTNAME=192.168.188.20
export AURA_HTTPS_HOSTNAME=192.168.188.20
export NEXT_PUBLIC_AURA_API_BASE_URL=http://192.168.188.20:18080
export AURA_JWT_PUBLIC_KEY_PEM="$(cat .staging-secrets/jwt-test-public.pem)"
```

环境变量只对当前 shell 有效。新开 SSH 会话后必须重新执行本节。

## 配置检查

```bash
docker-compose \
  -f infra/compose/docker-compose.prod.yml \
  -p aura-staging \
  config >/tmp/aura-staging-compose-config.txt
```

配置检查失败时停止，不继续构建或重建容器。

## 完整构建和启动

部署前保存当前镜像作为本地回滚点：

```bash
ROLLBACK_TAG="$(date +%Y%m%d-%H%M%S)"

for service in api worker frontend; do
  image="aura-staging-${service}:latest"
  if docker image inspect "$image" >/dev/null 2>&1; then
    docker tag "$image" "aura-staging-${service}:rollback-${ROLLBACK_TAG}"
  fi
done

printf 'ROLLBACK_TAG=%s\n' "$ROLLBACK_TAG"
```

构建：

```bash
docker-compose \
  -f infra/compose/docker-compose.prod.yml \
  -p aura-staging \
  build api worker frontend
```

启动或更新完整测试栈：

```bash
docker-compose \
  -f infra/compose/docker-compose.prod.yml \
  -p aura-staging \
  up -d postgres migrate api worker frontend caddy
```

只更新前端：

```bash
docker-compose \
  -f infra/compose/docker-compose.prod.yml \
  -p aura-staging \
  build frontend

docker-compose \
  -f infra/compose/docker-compose.prod.yml \
  -p aura-staging \
  up -d --no-deps --force-recreate frontend
```

## 验收

检查容器：

```bash
docker-compose \
  -f infra/compose/docker-compose.prod.yml \
  -p aura-staging \
  ps
```

预期：

- `postgres` 为 `healthy`。
- `api` 为 `healthy`。
- `frontend` 为 `healthy`。
- `worker` 和 `caddy` 为 `Up`。
- `migrate` 成功退出。

HTTP 验收：

```bash
curl -fsS http://192.168.188.20:18080/readyz
curl -fsS http://192.168.188.20:13000/admin | grep -F 'AURA'

for path in / /admin /admin/orders /admin/stones /admin/users /admin/shipping; do
  curl -fsS -o /dev/null "http://192.168.188.20:13000${path}"
  printf '200 %s\n' "$path"
done
```

排查日志：

```bash
docker logs --tail 100 aura-staging-api-1
docker logs --tail 100 aura-staging-worker-1
docker logs --tail 100 aura-staging-frontend-1
docker logs --tail 100 aura-staging-caddy-1
```

日志中不得复制或回传敏感环境变量。

## 回滚

应用镜像回滚不回滚数据库 migration。数据库 migration 只追加，任何数据库回退都必须
单独评估并获得确认。

使用部署前记录的 `ROLLBACK_TAG`：

```bash
for service in api worker frontend; do
  docker tag \
    "aura-staging-${service}:rollback-${ROLLBACK_TAG}" \
    "aura-staging-${service}:latest"
done

docker-compose \
  -f infra/compose/docker-compose.prod.yml \
  -p aura-staging \
  up -d --no-deps --force-recreate api worker frontend
```

回滚后重新执行“验收”章节。不要删除失败版本镜像和日志，直到原因记录完成。

## 生产发布

正式环境发布前阅读：

- [生产部署 Runbook](runbooks/deploy.md)
- [回滚 Runbook](runbooks/rollback.md)
- [恢复 Runbook](runbooks/restore.md)
- [部署前置条件](superpowers/deployment-prerequisites.md)

测试环境通过不等于生产发布条件已满足。

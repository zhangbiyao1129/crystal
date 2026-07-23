#!/usr/bin/env bash
set -euo pipefail

# 从固定输入 backend/api/openapi.yaml 用固定生成器镜像重新生成 TypeScript client，
# 与已提交的共享目录 apps/src/api/generated 完全比对。无差异退出 0，有差异退出 1，
# 生成器错误原样非零退出。
#
# 使用 docker create + docker cp 传输文件（不用 bind mount），以便在 docker-in-docker
# 场景（宿主 daemon 看不到调用容器内的 worktree 路径）下也能正确工作。
SPEC="backend/api/openapi.yaml"
SHARED="apps/src/api/generated"
IMAGE="openapitools/openapi-generator-cli:v7.12.0"

[ -f "$SPEC" ] || { echo "missing $SPEC" >&2; exit 1; }
[ -d "$SHARED" ] || { echo "missing $SHARED" >&2; exit 1; }

TMP="$(mktemp -d)"
CID=""
cleanup() {
  [ -n "$CID" ] && docker rm -f "$CID" >/dev/null 2>&1 || true
  rm -rf "$TMP"
}
trap cleanup EXIT

CID="$(docker create "$IMAGE" generate \
  -i /openapi.yaml -g typescript-fetch -o /out \
  --additional-properties=supportsES6=true,npmVersion=10.9.2)"
docker cp "$SPEC" "$CID:/openapi.yaml"
docker start -a "$CID"
docker cp "$CID:/out/." "$TMP/"

diff -ru \
  --exclude='web-client.mjs' \
  --exclude='web-client.mjs.d.ts' \
  "$SHARED" "$TMP"
echo "generated client matches $SHARED"

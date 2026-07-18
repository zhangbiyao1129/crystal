#!/usr/bin/env bash
set -euo pipefail

# 用法：verify-openapi-mock.sh <openapi-file>
# 从 OpenAPI 枚举 operationId 并与 fixture manifest 做集合相等校验；随后以 Prism 5.12.0
# 在 127.0.0.1:4010 起 mock，回放每个 fixture，用 jq -e 校验 envelope、状态码与业务错误码。
# EXIT/INT/TERM/断言失败时 kill/wait Prism 并删除日志。

if [ "$#" -ne 1 ]; then
  echo "usage: verify-openapi-mock.sh <openapi-file>" >&2
  exit 64
fi
SPEC="$1"
[ -f "$SPEC" ] || { echo "missing spec: $SPEC" >&2; exit 1; }
FX="scripts/fixtures/openapi-mock"
MANIFEST="$FX/manifest.json"
[ -f "$MANIFEST" ] || { echo "missing manifest: $MANIFEST" >&2; exit 1; }

PRISM_LOG="$(mktemp)"
PRISM_PID=""
cleanup() {
  if [ -n "$PRISM_PID" ]; then
    # setsid 使 PRISM_PID 成为进程组长；负号 kill 整个组，连带 npx 派生的 node 子进程，
    # 确保端口 4010 释放，避免连续多次调用时第二次 Prism 无法 bind。
    kill -TERM -"$PRISM_PID" 2>/dev/null || kill "$PRISM_PID" 2>/dev/null || true
    wait "$PRISM_PID" 2>/dev/null || true
  fi
  # 等端口彻底释放（最多 5 秒）
  for _ in $(seq 1 10); do
    curl -sf -o /dev/null "http://127.0.0.1:4010/" 2>/dev/null || break
    sleep 0.5
  done
  rm -f "$PRISM_LOG"
}
trap cleanup EXIT INT TERM

# 1. operationId 集合相等：OpenAPI vs manifest
spec_ops="$(ruby -ryaml -rjson -e '
  s=YAML.load_file(ARGV[0]); ids=[]
  s.fetch("paths").each{|_,i| i.each{|m,o| ids<<o["operationId"] if %w[get post put patch delete].include?(m)}}
  puts ids.sort.join("\n")' "$SPEC")"
manifest_ops="$(jq -r 'keys[]' "$MANIFEST" | sort)"
if [ "$spec_ops" != "$manifest_ops" ]; then
  echo "operationId set mismatch between spec and manifest" >&2
  diff <(echo "$spec_ops") <(echo "$manifest_ops") >&2 || true
  exit 1
fi

# 2. 每个错误 fixture 的 code 必须在 x-operation-error-codes 声明内
ruby -ryaml -rjson -e '
  spec=YAML.load_file(ARGV[0]); errmap=spec["x-operation-error-codes"]||{}
  Dir["scripts/fixtures/openapi-mock/*.error.*.json"].each do |f|
    fx=JSON.parse(File.read(f)); oid=fx["operationId"]; st=fx["expect_status"].to_s
    allowed=(errmap[oid]||{})[st]||[]
    fx["expect_error_code_in"].each do |c|
      unless allowed.include?(c)
        STDERR.puts "#{f}: code #{c} not in x-operation-error-codes[#{oid}][#{st}]"; exit 1
      end
    end
  end' "$SPEC"

# 3. 启动 Prism mock（setsid 新建进程组，便于清理时整组 kill）
setsid npx --yes @stoplight/prism-cli@5.12.0 mock "$SPEC" -p 4010 -h 127.0.0.1 >"$PRISM_LOG" 2>&1 &
PRISM_PID=$!
for i in $(seq 1 60); do
  if curl -sf -o /dev/null "http://127.0.0.1:4010/me" 2>/dev/null || grep -q "Prism is listening" "$PRISM_LOG" 2>/dev/null; then
    break
  fi
  if ! kill -0 "$PRISM_PID" 2>/dev/null; then echo "prism exited early" >&2; cat "$PRISM_LOG" >&2; exit 1; fi
  [ "$i" -eq 60 ] && { echo "prism did not become ready in 30s" >&2; cat "$PRISM_LOG" >&2; exit 1; }
  sleep 0.5
done

# 4. 回放全部 fixture
replayed=0
for f in "$FX"/*.json; do
  [ "$(basename "$f")" = "manifest.json" ] && continue
  oid="$(jq -r '.operationId' "$f")"
  method="$(jq -r '.method' "$f")"
  path="$(jq -r '.path' "$f")"
  want="$(jq -r '.expect_status' "$f")"
  env="$(jq -r '.envelope' "$f")"
  # 组装 curl header 参数
  hdr_args=()
  while IFS=$'\t' read -r k v; do
    [ -z "$k" ] && continue
    hdr_args+=(-H "$k: $v")
  done < <(jq -r '.headers // {} | to_entries[] | "\(.key)\t\(.value)"' "$f")
  body_args=()
  if jq -e 'has("body")' "$f" >/dev/null; then
    body_args=(--data "$(jq -c '.body' "$f")")
  fi
  resp="$(curl -s -o /tmp/prism-body.$$ -w '%{http_code}' -X "$method" \
    "${hdr_args[@]}" "${body_args[@]}" "http://127.0.0.1:4010${path}")"
  if [ "$resp" != "$want" ]; then
    echo "$oid: status $resp, want $want" >&2; cat /tmp/prism-body.$$ >&2; rm -f /tmp/prism-body.$$; exit 1
  fi
  if [ "$env" = "success" ]; then
    jq -e '.data != null and (.request_id | type=="string")' /tmp/prism-body.$$ >/dev/null \
      || { echo "$oid: success envelope invalid" >&2; cat /tmp/prism-body.$$ >&2; rm -f /tmp/prism-body.$$; exit 1; }
  else
    jq -e '(.error.code | type=="string") and (.error.message | type=="string") and (.request_id | type=="string")' /tmp/prism-body.$$ >/dev/null \
      || { echo "$oid: error envelope invalid" >&2; cat /tmp/prism-body.$$ >&2; rm -f /tmp/prism-body.$$; exit 1; }
  fi
  rm -f /tmp/prism-body.$$
  replayed=$((replayed+1))
done
echo "replayed $replayed fixtures across $(jq 'keys|length' "$MANIFEST") operations; envelopes and statuses valid"

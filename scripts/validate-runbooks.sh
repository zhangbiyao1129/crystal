#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 1 ]]; then
  printf 'usage: %s <runbook-directory>\n' "$0" >&2
  exit 64
fi

directory="$1"
[[ -d "$directory" ]] || {
  printf 'runbook directory not found: %s\n' "$directory" >&2
  exit 64
}

require_headings() {
  file="$1"
  shift
  [[ -f "$file" ]] || {
    printf 'missing runbook: %s\n' "$file" >&2
    exit 1
  }
  for heading in "$@"; do
    grep -Fq "## ${heading}" "$file" || {
      printf 'missing heading %s in %s\n' "$heading" "$file" >&2
      exit 1
    }
  done
  if grep -Eiq '\b(TODO|TBD|PLACEHOLDER)\b|待补充|稍后填写' "$file"; then
    printf 'placeholder found in %s\n' "$file" >&2
    exit 1
  fi
}

require_headings "$directory/deploy.md" 目标 前置条件 发布步骤 验证
require_headings "$directory/rollback.md" 触发条件 回滚步骤 验证
require_headings "$directory/restore.md" 触发条件 恢复步骤 验证
require_headings "$directory/incident.md" 分级 排查 升级 复盘

grep -Fq 'production-acceptance-test.sh' "$directory/deploy.md"
grep -Fq 'down -v --remove-orphans' "$directory/rollback.md"
grep -Fq 'restore-test.sh' "$directory/restore.md"
grep -Fq 'request_id' "$directory/incident.md"

printf 'Runbooks valid\n'

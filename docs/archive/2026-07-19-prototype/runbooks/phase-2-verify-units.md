# Phase 2 — 逐 unit 真实过门禁

按依赖顺序 U001→U030 逐个走完整闭环并真实过 validator。每个 unit 的 6 提交编排、复核规则、验证基线与环境适配见 Skill `aura-blueprint-driver`（本文件不重复，只列本阶段专属事项）。

前置：Phase 1 出口条件已满足。

## 单个 unit 的流转

1. 从 `docs/superpowers/execution-units.yaml` 读当前 unit 的 `depends_on / files / red_files / red / red_command / implement / green / evidence`。
2. 确认所有 `depends_on` 的 unit 已 `complete`；未完成则先做依赖。
3. 按 Skill 铁律 A 的 6 提交编排执行：activate → red → impl → review（独立子代理复核，本项目用 fable 档，规则见铁律 B）→ evidence → complete。
4. 跑 validator（基线 = impl commit，容器带 git+go+ruby，见铁律 C）。
5. EXIT=0 → unit 收官，子代理关闭，进入下一个；EXIT≠0 → 按铁律 D 失败处置。

## 依赖顺序参考

台账已声明每个 unit 的 `depends_on`，按拓扑序执行。注意跨阶段依赖，例如 `U003`（T07）依赖 `U022A`（T06），定义位置虽靠前但需先完成 U022A。执行前用 `depends_on` 字段确认，不按 YAML 书写顺序盲跑。

## 需要真实外部资源的 unit

- **依赖 docker compose 的 unit**（U005 起需内部 PostgreSQL）：在 ThinkPad 用内部 postgres 容器，随 `COMPOSE_PROJECT_NAME` 隔离，用后 `docker compose down -v --remove-orphans` 清理（见对应 unit 的 red_command，多数已内置 EXIT trap 清理）。
- **外部联调 unit**：`U003`（iOS/Android provider 登录探针）、`U026`（原生真机 attestation/支付/推送流程 + 在线校验）。无凭据环境无法完成。标 `blocked_external`，在 ledger 补齐 `blocker / needed_from_user / offline_work_remaining` 三字段，不伪造 complete。

## 机器结果 JSON schema

evidence 提交须写 `docs/evidence/results/<unit-id>.json`，由工具生成（`ruby -rjson`，值经环境变量传入，不手拼 shell 引号）。validator 的 `validate_green_result!` 校验以下 14 个必填字段，缺一即拒：

| 字段 | 含义 | 约束 |
|---|---|---|
| `unit_id` | 单元 ID | 等于该 unit 的 id |
| `red_command` | 红测命令原文 | 等于台账 `red_command`，非空 |
| `red_exit_code` | 红测退出码 | 整数且 ≠ 0 |
| `red_assertion` | 红测关键失败输出片段 | 非空，重放时须在输出中出现 |
| `green_command` | 绿测命令原文 | 等于台账 `green` |
| `command_sha256` | green 命令的 SHA-256 | `Digest::SHA256.hexdigest(green_command)` |
| `tested_commit` | 被测提交 | 等于该 unit 的 `implementation_commit` |
| `exit_code` | 绿测退出码 | 必须为 `0` |
| `executed_at_utc` | 执行时间 | UTC ISO-8601，形如 `2026-07-16T00:00:00Z` |
| `executor_id` | 执行者身份 | 等于 impl 提交的 git author email |
| `reviewer_id` | 复核者身份 | 非空，且 ≠ `executor_id` |
| `reviewer_command` | 复核所用命令 | 等于 `green_command` |
| `reviewer_result` | 复核结论 | 必须为 `"PASS"` |
| `reviewer_commit` | 复核提交 SHA | 40 位十六进制，是 impl 后代、evidence 祖先，其 git author = `reviewer_id` |

最小样例：

```json
{
  "unit_id": "U004",
  "red_command": "cd backend && go test ./internal/platform/httpx -run '^TestHealthz$'",
  "red_exit_code": 1,
  "red_assertion": "go: go.mod file not found",
  "green_command": "cd backend && go test ./internal/platform/httpx -run '^TestHealthz$'",
  "command_sha256": "<green_command 的 sha256>",
  "tested_commit": "<implementation_commit SHA>",
  "exit_code": 0,
  "executed_at_utc": "2026-07-16T00:00:00Z",
  "executor_id": "executor@example.invalid",
  "reviewer_id": "reviewer@example.invalid",
  "reviewer_command": "cd backend && go test ./internal/platform/httpx -run '^TestHealthz$'",
  "reviewer_result": "PASS",
  "reviewer_commit": "<reviewer 提交 SHA>"
}
```

## 每 unit 出口条件

- unit status = `complete`（validator EXIT=0）或 `blocked_external`（三字段齐全）。
- 机器结果 `docs/evidence/results/<unit-id>.json` 与证据 `docs/evidence/<unit-id>.md` 均已提交且与 evidence 提交一致。

## 阶段出口条件

- U001→U030 全部为 `complete` 或 `blocked_external`，无 `active` / `planned` 残留。
- 全套校验脚本 exit 0：
  ```bash
  ruby docs/superpowers/scripts/validate-yaml-unique-keys.rb \
    docs/superpowers/agent-execution-manifest.yaml \
    docs/superpowers/execution-units.yaml \
    docs/superpowers/contracts/openapi.yaml
  ruby docs/superpowers/scripts/test_validate_execution_manifest.rb
  ```
- 注：最终 `--release` 交付门禁不在本阶段跑，属 Phase 3 出口条件（见 phase-3 runbook）。

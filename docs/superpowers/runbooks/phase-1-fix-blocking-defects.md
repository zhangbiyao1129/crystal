# Phase 1 — 修阻塞缺陷

先修会卡死后续多个 unit 的规格 bug，再进 Phase 2。这些是"任何 unit 都无法绕过"的门禁拒绝，非某 unit 特有的实现问题。

## 已知阻塞缺陷

### 缺陷 1：go.mod / go.sum 共享文件不在 per-unit 白名单内

**症状：** validator 报 `changed files outside whitelist: backend/go.sum`（或 `backend/go.mod`）。

**根因：** validator 的文件白名单是 per-unit 的（`validate-execution-manifest.rb` 第 354-373 行，只允许该 unit `files + red_files` 内的文件变更）。但 `backend/go.mod` 与 `backend/go.sum` 是**贯穿多个 unit 的共享文件**——每个引入新 Go 外部依赖的 unit 执行 `go get` 都会同时修改这两个文件。

**证据（2026-07-16 实测 + 台账核对）：**
- 只有 `U004` 的 `files` 含 `backend/go.mod`；**无任何 unit** 的 files 含 `backend/go.sum`。
- 会引入新 Go 外部依赖、因而会改动 go.mod/go.sum 的 unit 至少包括：`U004`（chi 路由）、`U008`（sqlc runtime）、`U011`（JWT 验证库）、`U018`（attestation/stripe）、`U019`（stripe webhook）、`U021`（退款 provider）、`U022A`（storage/push provider）、`U023`（email/push provider）。
- U004 在 ThinkPad 实测时，因用标准库改写（不产生 go.sum）才绕过；真实实现用 chi/sqlc/stripe 时必然撞此缺陷。

**修复（择一，进 Phase 2 前定）：**

- **方案 A（推荐）：把 go.mod/go.sum 纳入全局允许清单。** 注意：经核实（2026-07-16），validator **不读取** `execution-units.yaml` 顶部的 `always_allowed_files` 字段——该字段目前是装饰性的，真正的共享文件白名单**硬编码在 validator 源码**中。因此方案 A 需两处一起改：
  1. 在 `execution-units.yaml` 的 `always_allowed_files` 追加 `backend/go.mod`、`backend/go.sum`（保持台账自文档化）。
  2. 在 `validate-execution-manifest.rb` 的三处硬编码白名单同步追加这两个文件：第 295 行 `allowed_evidence_files`、第 355-356 行 `allowed_files`（active/complete 变更集校验）；第 281 行 `unexpected_red_files` 一般无需（red 阶段不 `go get`），按需评估。
  3. 更彻底的做法：让 validator 读取 `always_allowed_files` 字段并统一注入各白名单，消除硬编码与字段的割裂。此为可选改进，改动后须补/跑 validator 自检测试。
- **方案 B：给每个引入依赖的 unit 的 `files` 补 `backend/go.mod`、`backend/go.sum`。** 缺点：遗漏某个 unit 就会再次卡死，维护面大。

**验证：**
```bash
cd /Users/kanyun/zhangxiuzi/crystal
ruby docs/superpowers/scripts/test_validate_execution_manifest.rb
ruby docs/superpowers/scripts/validate-yaml-unique-keys.rb \
  docs/superpowers/agent-execution-manifest.yaml \
  docs/superpowers/execution-units.yaml \
  docs/superpowers/contracts/openapi.yaml
```
两条都必须 exit 0。若改了 validator 源码，另需其自检测试通过。

## 重新定位受影响 unit

进 Phase 2 前，重跑以下命令确认当前所有会引入 Go 依赖、但 files 未含 go.sum 的 unit：
```bash
cd /Users/kanyun/zhangxiuzi/crystal
grep -oE 'id: U[0-9A-Z]+,[^}]*files: \[[^]]*\]' docs/superpowers/execution-units.yaml | \
  grep -E 'backend/' | grep -vE 'backend/go\.sum' | grep -oE 'id: U[0-9A-Z]+'
```

## 发现新阻塞缺陷时

Phase 2 若撞到其它"任何 unit 都无法绕过"的门禁拒绝，回本 Runbook 记录：症状、根因（定位到 validator 行号）、受影响范围、修复方案、验证命令。

## 出口条件

- go.mod/go.sum 的共享文件问题已按方案 A 或 B 修复。
- 上述两条校验命令 exit 0（若改 validator 源码，其自检测试亦 exit 0）。

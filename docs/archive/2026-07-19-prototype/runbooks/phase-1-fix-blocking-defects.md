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

- **方案 A（已实施）：把 go.mod/go.sum 纳入全局允许清单。** 2026-07-16 修复前，validator **不读取** `execution-units.yaml` 顶部的 `always_allowed_files` 字段，该字段是装饰性的，共享文件白名单硬编码在 validator 源码。Phase 1 已将该字段改为白名单单一事实来源：
  1. 在 `execution-units.yaml` 的 `always_allowed_files` 追加 `backend/go.mod`、`backend/go.sum`，保持台账自文档化。
  2. `validate-execution-manifest.rb` 读取 `always_allowed_files`，替换 `<unit-id>` / `<phase-id>` 占位符后统一注入 evidence 与 active/complete 变更集白名单，消除硬编码割裂。
  3. red 与 completion attestation 阶段仍使用各自的严格白名单，不允许在 red 阶段执行 `go get`，也不允许 complete 提交修改 Go 模块文件。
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

## 已修复阻塞缺陷

### 缺陷 2：目录型 files / red_files 被当作精确文件名

**症状：** U001 的 `red_files: [apps/mobile]` 已声明整个目录，但 validator 报 `red_commit changes non-test files: apps/mobile/...`。

**根因：** 总变更白名单已支持无扩展名目录前缀，Red 提交白名单仍使用数组精确差集，两个门禁的路径语义不一致。

**修复：** 提取统一的 `path_allowed?`，让 Red 与总变更白名单都按相同规则识别目录前缀；新增真实临时 Git fixture，覆盖嵌套目录下的 Red 文件。

**验证：** `ruby docs/superpowers/scripts/test_validate_execution_manifest.rb`，30 runs / 127 assertions 全部通过。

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

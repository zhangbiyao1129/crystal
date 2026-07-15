# Phase 2 — 逐 unit 真实过门禁

按依赖顺序 U001→U030 逐个走完整闭环并真实过 validator。每个 unit 的 6 提交编排、复核规则、验证基线与环境适配见 Skill `aura-blueprint-driver`（本文件不重复，只列本阶段专属事项）。

前置：Phase 1 出口条件已满足。

## 单个 unit 的流转

1. 从 `docs/superpowers/execution-units.yaml` 读当前 unit 的 `depends_on / files / red_files / red / red_command / implement / green / evidence`。
2. 确认所有 `depends_on` 的 unit 已 `complete`；未完成则先做依赖。
3. 按 Skill 铁律 A 的 6 提交编排执行：activate → red → impl → review（fable 子代理，独立 git author，见铁律 B）→ evidence → complete。
4. 跑 validator（基线 = impl commit，容器带 git+go+ruby，见铁律 C）。
5. EXIT=0 → unit 收官，子代理关闭，进入下一个；EXIT≠0 → 按铁律 D 失败处置。

## 依赖顺序参考

台账已声明每个 unit 的 `depends_on`，按拓扑序执行。注意跨阶段依赖，例如 `U003`（T07）依赖 `U022A`（T06），定义位置虽靠前但需先完成 U022A。执行前用 `depends_on` 字段确认，不按 YAML 书写顺序盲跑。

## 需要真实外部资源的 unit

- **依赖 docker compose 的 unit**（U005 起需内部 PostgreSQL）：在 ThinkPad 用内部 postgres 容器，随 `COMPOSE_PROJECT_NAME` 隔离，用后 `docker compose down -v --remove-orphans` 清理（见对应 unit 的 red_command，多数已内置 EXIT trap 清理）。
- **外部联调 unit**：`U003`（iOS/Android provider 登录探针）、`U026`（原生真机 attestation/支付/推送流程 + 在线校验）。无凭据环境无法完成。标 `blocked_external`，在 ledger 补齐 `blocker / needed_from_user / offline_work_remaining` 三字段，不伪造 complete。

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

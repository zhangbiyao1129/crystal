# AURA 蓝图自驱补全流程实现计划

> **面向 AI 代理的工作者：** 必需子技能：使用 superpowers:subagent-driven-development（推荐）或 superpowers:executing-plans 逐任务实现此计划。步骤使用复选框（`- [ ]`）语法来跟踪进度。

**目标：** 交付一套可复用 Skill（`aura-blueprint-driver`）加三份仓库内阶段 Runbook，让 AI 能按固化的门禁编排契约继续补全 AURA 蓝图。

**架构：** 两层职责分离——Skill（`~/ai-rules/skills/`）承载跨项目可复用的执行纪律与 validator 门禁编排契约，不含项目硬路径；三份 Runbook（`docs/superpowers/runbooks/`）承载 AURA 专属的三阶段清单与出口条件。本次只交付流程本身，不执行补全动作。

**技术栈：** Markdown、YAML（registry/profiles）、Ruby 发布脚本（~/ai-rules 现有工具链）。

设计来源：`docs/archive/2026-07-19-prototype/specs/2026-07-16-blueprint-driver-process-design.md`。

---

## 文件结构

**仓库内（crystal 仓库）：**

- 创建：`docs/archive/2026-07-19-prototype/runbooks/phase-1-fix-blocking-defects.md` — 修阻塞缺陷阶段清单与出口条件。
- 创建：`docs/archive/2026-07-19-prototype/runbooks/phase-2-verify-units.md` — 逐 unit 过门禁阶段清单与出口条件。
- 创建：`docs/archive/2026-07-19-prototype/runbooks/phase-3-complete-specs.md` — 触发式补规格空白阶段清单与出口条件。

**全局配置（~/ai-rules，改动前须用户确认）：**

- 创建：`~/ai-rules/skills/aura-blueprint-driver/SKILL.md` — Skill 正文：执行纪律 + 门禁编排契约。
- 修改：`~/ai-rules/skills/registry.yaml` — 登记新 skill。
- 修改：`~/ai-rules/agents/profiles.yaml` — 授权 skill 给 codex/claude profile。

**职责边界：** Skill 只写"怎么做对"（可复用），Runbook 只写"这阶段做什么"（AURA 专属）。Skill 不出现任何 `docs/superpowers/...` 硬路径。

---

### 任务 1：创建 Phase 1 Runbook（修阻塞缺陷）

**文件：**
- 创建：`docs/archive/2026-07-19-prototype/runbooks/phase-1-fix-blocking-defects.md`

- [ ] **步骤 1：先精确定位所有需要补 go.sum 的 unit**

运行：
```bash
cd /Users/kanyun/zhangxiuzi/crystal
grep -oE 'id: U[0-9A-Z]+.*?files: \[[^]]*\]' docs/superpowers/execution-units.yaml | \
  grep -E 'backend/go\.mod' | grep -vE 'backend/go\.sum' | grep -oE 'id: U[0-9A-Z]+'
```
预期：列出所有 files 含 `backend/go.mod` 但不含 `backend/go.sum` 的 unit id。把结果记入下一步的清单。

- [ ] **步骤 2：写 Phase 1 Runbook**

创建 `docs/archive/2026-07-19-prototype/runbooks/phase-1-fix-blocking-defects.md`，内容：

````markdown
# Phase 1 — 修阻塞缺陷

先修会卡死后续所有 unit 的规格 bug，再进 Phase 2。

## 已知阻塞缺陷

### go.sum 文件白名单缺陷

**症状：** validator 报 `changed files outside whitelist: backend/go.sum`。

**根因：** 使用外部依赖的 Go unit 在 `go mod tidy` 后必然生成 `backend/go.sum`，但该 unit 的 `files` 白名单未列它，validator 第 366-373 行拒绝。

**受影响 unit：** 步骤 1 grep 命令输出的全部 unit（首次执行时至少含 U004；实际以命令输出为准）。

**修复：** 给每个受影响 unit 的 `files` 数组补 `backend/go.sum`。改 `docs/superpowers/execution-units.yaml`。

**验证：**
```bash
ruby docs/superpowers/scripts/test_validate_execution_manifest.rb
ruby docs/superpowers/scripts/validate-yaml-unique-keys.rb \
  docs/superpowers/agent-execution-manifest.yaml \
  docs/superpowers/execution-units.yaml \
  docs/superpowers/contracts/openapi.yaml
```
两条都必须 exit 0。

## 发现新阻塞缺陷时

Phase 2 若撞到其它"任何 unit 都无法绕过"的门禁拒绝（非某 unit 特有），回到本 Runbook 记录：症状、根因（定位到 validator 行号）、受影响范围、修复、验证命令。

## 出口条件

- 所有 files 含 `backend/go.mod` 的 unit，其 files 也含 `backend/go.sum`。
- 上述两条校验命令 exit 0。
````

- [ ] **步骤 3：验证 Runbook 不破坏现有校验**

运行：
```bash
cd /Users/kanyun/zhangxiuzi/crystal
ruby docs/superpowers/scripts/test_validate_execution_manifest.rb
```
预期：PASS（新增 md 文件不影响执行台账自检）。

- [ ] **步骤 4：Commit**

```bash
git add docs/archive/2026-07-19-prototype/runbooks/phase-1-fix-blocking-defects.md
git commit -m "docs(runbook): 增加 Phase 1 修阻塞缺陷清单"
```

---

### 任务 2：创建 Phase 2 Runbook（逐 unit 过门禁）

**文件：**
- 创建：`docs/archive/2026-07-19-prototype/runbooks/phase-2-verify-units.md`

- [ ] **步骤 1：写 Phase 2 Runbook**

创建 `docs/archive/2026-07-19-prototype/runbooks/phase-2-verify-units.md`，内容：

````markdown
# Phase 2 — 逐 unit 真实过门禁

按依赖顺序 U001→U030 逐个走完整闭环并真实过 validator。每个 unit 的 6 提交编排、复核规则、验证基线与环境适配见 Skill `aura-blueprint-driver`（本文件不重复，只列本阶段专属事项）。

前置：Phase 1 出口条件已满足。

## 单个 unit 的流转

1. 从 `docs/superpowers/execution-units.yaml` 读当前 unit 的 `depends_on / files / red_files / red / red_command / implement / green / evidence`。
2. 确认所有 `depends_on` 的 unit 已 `complete`；未完成则先做依赖。
3. 按 Skill 的 6 提交编排执行：activate → red → impl → review（fable 子代理，独立 git author）→ evidence → complete。
4. 跑 validator（基线 = impl commit，容器带 git+go+ruby，见 Skill 环境适配）。
5. EXIT=0 → unit 收官，子代理关闭，进入下一个；EXIT≠0 → 按 Skill 失败处置。

## 需要真实外部资源的 unit

- **依赖 docker compose 的 unit**（U005 起需 PostgreSQL）：在 ThinkPad 用内部 postgres 容器，随 `COMPOSE_PROJECT_NAME` 隔离，用后 `down -v` 清理（见对应 unit 的 red_command）。
- **外部联调 unit**（U003 iOS/Android provider 探针、U026 原生真机流程）：无凭据环境无法完成。标 `blocked_external`，在 ledger 补 `blocker / needed_from_user / offline_work_remaining` 三字段，不伪造 complete。

## 每 unit 出口条件

- unit status = `complete`（过 validator）或 `blocked_external`（三字段齐全）。

## 阶段出口条件

- U001→U030 全部为 `complete` 或 `blocked_external`，无 `active`/`planned` 残留。
````

- [ ] **步骤 2：验证 Runbook 不破坏现有校验**

运行：
```bash
cd /Users/kanyun/zhangxiuzi/crystal
ruby docs/superpowers/scripts/test_validate_execution_manifest.rb
```
预期：PASS。

- [ ] **步骤 3：Commit**

```bash
git add docs/archive/2026-07-19-prototype/runbooks/phase-2-verify-units.md
git commit -m "docs(runbook): 增加 Phase 2 逐 unit 过门禁清单"
```

---

### 任务 3：创建 Phase 3 Runbook（补规格空白）

**文件：**
- 创建：`docs/archive/2026-07-19-prototype/runbooks/phase-3-complete-specs.md`

- [ ] **步骤 1：写 Phase 3 Runbook**

创建 `docs/archive/2026-07-19-prototype/runbooks/phase-3-complete-specs.md`，内容：

````markdown
# Phase 3 — 补规格空白

触发式阶段：不是一次性任务，而是 Phase 2 中每当某 unit 的规格不足以实现时就地补全。与 Phase 2 交织进行。

## 触发条件

实现某 unit 时，发现其相关的 spec / plan / contract 存在下列任一情况即触发：

- 占位符：`待定`、`TODO`、未完成章节。
- 模糊：需求可被两种方式理解。
- 矛盾：spec 与 contract 或 execution-units 之间不一致。

## 补全动作

1. 定位缺口所在文件与行（`docs/superpowers/` 下的 specs/plans/contracts）。
2. 就地补全：占位符改为明确内容；模糊需求选定一种写法写明；矛盾以 `openapi.yaml`/状态机/schema/校验脚本为单一事实来源对齐。
3. 补全后重跑受影响的 validator，确认一致性：
   ```bash
   ruby docs/superpowers/scripts/validate-yaml-unique-keys.rb \
     docs/superpowers/agent-execution-manifest.yaml \
     docs/superpowers/execution-units.yaml \
     docs/superpowers/contracts/openapi.yaml
   ruby docs/superpowers/scripts/test_validate_execution_manifest.rb
   ```
4. 只改与当前 unit 相关的缺口，不顺手重构无关规格。

## 出口条件

- 33 unit 全部 `complete` 或 `blocked_external`。
- 全套校验脚本 exit 0。
- `ruby docs/superpowers/scripts/validate-execution-manifest.rb docs/superpowers/agent-execution-manifest.yaml --release` 能跑：要么通过，要么仅因 `blocked_external` unit 卡住（此时记录待用户提供的外部凭据）。
````

- [ ] **步骤 2：验证 Runbook 不破坏现有校验**

运行：
```bash
cd /Users/kanyun/zhangxiuzi/crystal
ruby docs/superpowers/scripts/test_validate_execution_manifest.rb
```
预期：PASS。

- [ ] **步骤 3：Commit**

```bash
git add docs/archive/2026-07-19-prototype/runbooks/phase-3-complete-specs.md
git commit -m "docs(runbook): 增加 Phase 3 补规格空白清单"
```

---

### 任务 4：写 Skill 正文 SKILL.md

**文件：**
- 创建：`~/ai-rules/skills/aura-blueprint-driver/SKILL.md`

- [ ] **步骤 1：创建 skill 目录与 SKILL.md**

创建 `~/ai-rules/skills/aura-blueprint-driver/SKILL.md`。frontmatter 遵循现有 skill 的 `name + description` 格式（description 末尾注明"仅在用户显式调用或明确要求继续补全 AURA 蓝图时触发，不自动触发"）。正文内容：

````markdown
---
name: aura-blueprint-driver
description: AURA 蓝图自驱补全的执行纪律与 validator 门禁编排契约——6 提交闭环、锚点延迟写入、PENDING 哨兵、验证基线选择、子代理独立复核、bash -lc 环境适配。仅在用户显式 /aura-blueprint-driver 或明确要求继续补全 AURA 蓝图时调用，不自动触发。
---

# AURA 蓝图自驱补全

## 用途

按固化的门禁编排契约，让 AI 继续补全一个由 execution-units 台账 + validator 门禁驱动的蓝图。本技能只承载"怎么做对"（可复用纪律），项目专属的阶段清单读**本项目 runbooks 目录**下的 phase-1/2/3 文件。

## 何时读哪份 Runbook

- 开工前先读本项目 runbooks 目录的三份 phase 文件，确认当前处于哪个阶段。
- 三阶段串行：Phase 1（修阻塞缺陷）→ Phase 2（逐 unit 过门禁）→ Phase 3（补规格空白，与 Phase 2 交织）。阶段未达出口条件不进下一阶段。

## 铁律 A：git 提交编排契约

一个 unit 的完整闭环是 6 个提交：`activate → red → impl → review → evidence → complete`。

1. **锚点字段延迟写入**：`red_commit / implementation_commit / evidence_commit` 在 activate 阶段**绝不预写**（写 PENDING 也不行），必须留空。各自在对应提交发生后首次从空写入真 SHA。原因：validator 只放行"从空首次写入"，基线里非空字段的后续改动会被判"篡改冻结锚点"。
2. **evidence_commit 用 PENDING 哨兵**：evidence 提交里该字段写字符串 `"PENDING"`；complete 提交回填其父提交 SHA。原因：避免提交哈希自引用。
3. **验证基线选择**：跑 validator 时 `AURA_VALIDATION_BASE` 必须指向"锚点字段仍为空的提交"（即 impl commit）。否则 complete 回填 SHA 触发锚点冻结失败。
4. 各提交只改该阶段允许的文件（red 只动 red_files；evidence 只动 evidence/results/ledger/manifest）。

## 铁律 B：子代理独立复核

- executor 与 reviewer 必须是**不同 git author**（email 不同）。
- reviewer 用 fable 级子代理：独立跑一遍该 unit 的 green 命令，产出一个 reviewer 提交（改本项目 evidence 阶段汇总文件，在白名单内），返回 PASS/FAIL 与未覆盖风险。
- reviewer 提交必须严格晚于 impl、早于 evidence，且是 impl 的后代、evidence 的祖先。
- 复核完即关闭子代理，可复用时优先复用。

## 铁律 C：环境适配

- 验证容器必须同时有 `git + go + ruby`，且 `go` 在 `bash -lc` 的 PATH 中（官方 golang 镜像需软链 `/usr/local/go/bin/go` 到 `/usr/local/bin/go`）。原因：validator 用 `bash -lc` 重放测试。
- 中文规格需 `LANG=C.UTF-8 LC_ALL=C.UTF-8`，否则 ruby 以 US-ASCII 读中文标题报编码错。
- 机器结果 JSON 用工具（ruby -rjson）生成，值经环境变量传入，不手拼 shell 引号。

## 铁律 D：失败处置

- 同一门禁错误连续 2 次修不好，停下报告根因，不盲目重试。
- 区分 UI 状态 / 会话文件状态 / 实际任务状态，不把界面提示当任务失败。

## 验证命令

每个 unit 收官前跑（容器内、基线 = impl commit）：
`ruby <项目>/scripts/validate-execution-manifest.rb <项目>/agent-execution-manifest.yaml`
EXIT=0 方可收官。全阶段结束跑 `--release` 确认交付门禁。
````

- [ ] **步骤 2：本地校验 SKILL.md frontmatter 可读**

运行：
```bash
head -3 ~/ai-rules/skills/aura-blueprint-driver/SKILL.md
```
预期：输出 `---` 起始的 frontmatter，`name: aura-blueprint-driver`。

- [ ] **步骤 3：暂不 commit**

此文件在 `~/ai-rules`（用户全局配置），不属于 crystal 仓库。commit/发布由任务 6 统一处理并经用户确认。

---

### 任务 5：登记 registry.yaml 与 profiles.yaml

**文件：**
- 修改：`~/ai-rules/skills/registry.yaml`
- 修改：`~/ai-rules/agents/profiles.yaml`

- [ ] **步骤 1：在 registry.yaml 追加条目**

在 `~/ai-rules/skills/registry.yaml` 的 `skills:` 列表末尾（保持字母/现有排列风格）追加：
```yaml
  - id: aura-blueprint-driver
    title: "AURA 蓝图自驱补全"
    entry: "skills/aura-blueprint-driver/SKILL.md"
    status: active
```

- [ ] **步骤 2：在 profiles.yaml 两个 profile 授权**

在 `~/ai-rules/agents/profiles.yaml` 中，`codex` 与 `claude` 两个 profile 的 `skills.include` 列表各追加一行：
```yaml
        - aura-blueprint-driver
```

- [ ] **步骤 3：校验 registry/profiles 格式**

运行：
```bash
cd ~/ai-rules && ruby scripts/validate-capabilities.rb
```
预期：exit 0，无 schema 错误、无未注册引用。

- [ ] **步骤 4：暂不 commit**

同任务 4，commit/发布在任务 6 经用户确认后统一执行。

---

### 任务 6：发布 skill 并 commit（须用户确认）

**文件：** 仅执行发布脚本与 git 操作，不新增文件。

- [ ] **步骤 1：向用户确认发布**

发布会改动运行时目录（`~/.codex/skills`、`~/.agents/skills`、`~/.claude/skills`），属修改用户全局 Agent 能力。执行前明确告知用户将运行 publish + drift-check，并等待确认。

- [ ] **步骤 2：发布能力**

运行：
```bash
cd ~/ai-rules && ruby scripts/publish-capabilities.rb
```
预期：exit 0，输出显示 `aura-blueprint-driver` 已同步到各运行时目录。

- [ ] **步骤 3：漂移检查**

运行：
```bash
cd ~/ai-rules && ruby scripts/check-capability-drift.rb
```
预期：exit 0，无漂移。

- [ ] **步骤 4：commit ~/ai-rules 改动**

```bash
cd ~/ai-rules
git add skills/aura-blueprint-driver/SKILL.md skills/registry.yaml agents/profiles.yaml
git commit -m "feat(skill): 增加 aura-blueprint-driver 蓝图自驱补全技能"
```

- [ ] **步骤 5：提醒生效条件**

告知用户：Codex / Claude Code 可能需要新会话或重启才能加载新 skill。

---

## 自检

**规格覆盖度：** 设计文档五节——整体结构（任务 1-4 分层实现）、Skill 铁律 A/B/C/D（任务 4 SKILL.md）、三阶段 Runbook（任务 1/2/3）、角色数据流（任务 4 铁律 B + 任务 2 Runbook）、产出物与注册（任务 5/6）。全部覆盖。

**占位符扫描：** 计划内 Runbook/SKILL.md 均为完整成稿内容，无 TODO/待定。Phase 1 受影响 unit 清单由步骤 1 的 grep 命令实际产出，非占位。

**类型一致性：** 术语统一——6 提交序列 `activate/red/impl/review/evidence/complete` 在设计、SKILL.md、Phase 2 Runbook 三处一致；`AURA_VALIDATION_BASE`、`blocked_external` 三字段命名一致。

**边界纪律核对：** SKILL.md 正文只出现"本项目 runbooks 目录"，无 `docs/superpowers/...` 硬路径，符合 ai-rules 约束。

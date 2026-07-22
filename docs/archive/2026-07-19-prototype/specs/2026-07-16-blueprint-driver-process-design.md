# AURA 蓝图自驱补全流程设计

> 设计人：张碧垚　日期：2026-07-16

## 目标

为 AI 提供一套可执行、可复核的流程,让它按顺序继续补全并交付 AURA 蓝图(33 个 execution unit / 9 个 task),最终产出能过 validator release 门禁的后端程序。流程本身产出为一个可复用 Skill + 三份仓库内阶段 Runbook。

## 背景

2026-07-16 在 ThinkPad(docker 工具链)上实测了第一个后端 unit U004 的完整闭环,门禁最终 `EXIT=0`。过程暴露三类问题:

1. **阻塞性规格缺陷**:U004 的 `files` 未含 `go.sum`,而 `go mod tidy` 必然生成它,validator 文件白名单直接拒绝。凡使用外部依赖的 Go unit 都会撞此问题。
2. **隐藏编排契约**:validator 的提交锚点冻结、验证基线选择、PENDING 哨兵机制在文档中未说明,试错 4 次才摸对。AI 自驱大概率卡死于此。
3. **环境适配**:validator 用 `bash -lc` 重放测试,要求 `go` 在 login shell PATH;中文规格需 `LANG=C.UTF-8`。

流程的价值在于把这些隐性知识固化,让 AI 不再重复踩坑。

## 整体结构

两层职责分离:

```
Skill: aura-blueprint-driver  (~/ai-rules/skills/)
  职责:执行纪律 + 门禁编排契约(跨项目可复用)
        │ 引用(不硬编码项目路径,只说"读本项目 runbooks 目录")
        ▼
docs/superpowers/runbooks/  (AURA 仓库内,项目专属)
  ├── phase-1-fix-blocking-defects.md
  ├── phase-2-verify-units.md
  └── phase-3-complete-specs.md
```

- **Skill 管"怎么做对"**:环境、git 编排契约、复核规则、验证命令、失败处置。跨项目可复用,不含任何 `docs/superpowers/...` 硬路径。
- **Runbook 管"这阶段做什么"**:AURA 专属的三阶段清单与出口条件。
- 三阶段**串行且有门**:阶段 N 未达出口条件不进阶段 N+1。

## Skill 铁律(可复用核心)

### A. git 提交编排契约

一个 unit 的完整闭环是 6 个提交:`activate → red → impl → review → evidence → complete`。

- **锚点字段延迟写入**:`red_commit / implementation_commit / evidence_commit` 在 activate 阶段**绝不预写**(写 PENDING 也不行),必须留空。各自在对应提交发生后,首次从空写入真 SHA。原因:validator 第 240 行 `next if old[field].to_s.empty?` 只放行"从空首次写入";若基线里字段非空,后续改动被判"篡改冻结锚点"。
- **evidence_commit 用 PENDING 哨兵**:evidence 提交里写字符串 `"PENDING"`,complete 提交回填其父提交 SHA。原因:避免提交哈希自引用。
- **验证基线选择**:跑 validator 时 `AURA_VALIDATION_BASE` 必须指向"锚点字段仍为空的提交"(即 impl commit)。否则 complete 回填 SHA 触发锚点冻结校验失败。

### B. 子代理独立复核规则

- executor 与 reviewer 必须是**不同 git author**(email 不同),否则 validator 第 155 行拒绝。
- reviewer 用 fable 级子代理:独立跑一遍 green 命令,产出一个 reviewer 提交(改 `docs/evidence/<phase>.md`,在白名单内),返回 PASS/FAIL 与未覆盖风险。
- reviewer 提交必须严格晚于 impl、早于 evidence,且落在证据链内(是 impl 的后代、evidence 的祖先)。

### C. 环境适配

- 验证容器必须同时具备 `git + go + ruby`,且 `go` 在 `bash -lc` 的 PATH 中(官方 golang 镜像需软链 `/usr/local/go/bin/go` 到 `/usr/local/bin/go`)。原因:validator 用 `bash -lc` 重放测试命令。
- 中文规格文件需 `LANG=C.UTF-8 LC_ALL=C.UTF-8`,否则 ruby 以 US-ASCII 读中文标题报编码错。

### D. 失败处置

- 同一门禁错误连续 2 次修不好,停下报告根因,不盲目重试。
- 区分 UI 状态 / 会话文件状态 / 实际任务状态,不把界面提示当任务失败。

## 三阶段 Runbook

### Phase 1 — 修阻塞缺陷

先修会卡死后续所有 unit 的规格 bug。

- **已知:go.sum 白名单缺陷**。所有使用外部依赖的 Go unit(如 U004/U008/U018/U019)的 `files` 缺 `backend/go.sum`,`go mod tidy` 必然生成它,validator 白名单拒绝。给相关 unit 的 files 补 `backend/go.sum`。
- 做法:补 files → 跑 `test_validate_execution_manifest.rb` 确认门禁自检仍绿 → commit。
- **出口条件**:所有含 Go 依赖的 unit 的 files 已含 go.sum;全套校验脚本 exit 0。

### Phase 2 — 逐 unit 真实过门禁

按依赖顺序 U001→U030 逐个走完整闭环并真实过 validator。

- 每个 unit 套用 Skill 铁律 A 的 6 提交编排 + 铁律 B 的子代理复核。
- 依赖 docker compose 的 unit(U005 起)需起内部 PostgreSQL 容器。
- 无法在无凭据环境完成的 unit(U003/U026 外部联调)标 `blocked_external`,记录 `blocker / needed_from_user / offline_work_remaining`,不伪造 complete。
- **出口条件**:每个 unit 要么 complete(过门禁),要么 blocked_external(记录清楚)。

### Phase 3 — 补规格空白

触发式:Phase 2 中每当发现某 unit 的 spec/plan/contract 有占位、模糊或矛盾,就地补全。

- 不是一次性任务,而是撞到哪补到哪。
- 每次补全后重跑相关 validator 确认一致性。
- **出口条件**:33 unit 全部 complete 或 blocked_external,且 `--release` 门禁能跑(能过,或仅因 blocked_external 卡住)。

## 执行角色与数据流

- **主 AI = executor**(git email A):负责 activate/red/impl/evidence/complete 五个提交。
- **fable 子代理 = reviewer**(git email B ≠ A):只在复核关起,独立跑 green、产出 reviewer 提交,返回后即关闭。
- 复核串行依赖 impl 完成,故实际逐 unit 一个 reviewer;同阶段子代理并发上限 2。
- 每个 unit 收官前跑 validator(基线 = impl commit)。EXIT=0 进下一 unit;EXIT≠0 按铁律 D 处置。

## 产出物

**Skill 注册**(按 ~/ai-rules 标准路径):

1. 写 `~/ai-rules/skills/aura-blueprint-driver/SKILL.md`。
2. 登记 `~/ai-rules/skills/registry.yaml`。
3. 按需在 `~/ai-rules/agents/profiles.yaml` 授权。
4. validate → publish → drift-check。
5. 提醒:Codex / Claude Code 可能需新会话才生效。

**仓库产出物**:

- `docs/archive/2026-07-19-prototype/runbooks/phase-1-fix-blocking-defects.md`
- `docs/archive/2026-07-19-prototype/runbooks/phase-2-verify-units.md`
- `docs/archive/2026-07-19-prototype/runbooks/phase-3-complete-specs.md`
- 本设计文档。

**触发方式**:显式 `/aura-blueprint-driver` 或自然语言"继续补全 AURA 蓝图",不自动触发。

**边界纪律**:Skill 不写任何 `docs/superpowers/...` 硬路径,只引导"读本项目 runbooks 目录";只 require 已注册 skill/MCP,不定义新 MCP。

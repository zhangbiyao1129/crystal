# 原型文档归档与项目手册整理计划

> **面向 AI 代理的工作者：** 本计划用于收口 AURA Crystal 初版原型文档，不修改业务代码。

**目标：** 保留可执行的契约、证据和运行手册，归档原型阶段的方案文档，重写项目入口文档，并补齐 ThinkPad 测试环境部署手册。

**架构：** `README.md` 只承担项目入口和当前边界；`AGENTS.md` 只保留项目特例；`docs/README.md` 作为文档导航；`docs/deployment.md` 记录当前 ThinkPad 测试部署；`docs/archive/2026-07-19-prototype/` 保存历史方案、规格、阶段 Runbook 和状态快照。Manifest、execution units、evidence、contracts 与验证脚本保持原路径，避免破坏机器门禁。

**技术栈：** Markdown、YAML、Ruby 文档门禁、Docker Compose、ThinkPad 隔离测试环境。

---

### 任务 1：划分活动文档和归档文档

**文件：**
- 创建：`docs/README.md`
- 创建：`docs/archive/2026-07-19-prototype/README.md`
- 移动：`docs/superpowers/plans/*.md`（保留本计划）
- 移动：`docs/superpowers/specs/*.md`
- 移动：`docs/superpowers/runbooks/phase-*.md`
- 移动：`docs/当前工作状态-2026-07-19.md`

- [x] 只保留契约、manifest、execution units、evidence、验证脚本和生产 Runbook 在活动路径。
- [x] 在归档索引中说明不可移动的 evidence 与机器门禁目录。
- [x] 更新 manifest 和 Markdown 中指向已移动文档的路径。

### 任务 2：重写项目入口规则

**文件：**
- 修改：`README.md`
- 修改：`AGENTS.md`

- [x] README 聚焦产品范围、当前原型边界、目录、启动、验证和部署入口。
- [x] AGENTS 只保留项目目录边界、事实来源、验证矩阵、ThinkPad 约束和安全规则。
- [x] 移除重复全局规则、历史进度数字和不可执行的外部资源承诺。

### 任务 3：补齐测试环境部署手册

**文件：**
- 创建：`docs/deployment.md`
- 修改：`docs/runbooks/deploy.md`

- [x] 写明 ThinkPad 主机、Compose 项目、端口、服务拓扑和非生产边界。
- [x] 提供不暴露密钥的同步、构建、启动、验证和回滚命令。
- [x] 区分原型测试部署与生产发布 Runbook。

### 任务 4：验证文档收口

**文件：**
- 修改：`docs/superpowers/agent-execution-manifest.yaml`
- 修改：涉及归档路径的 Markdown/YAML 文档

- [x] 运行 `git diff --check`。
- [x] 运行 `ruby scripts/test_u029_contract.rb`。
- [x] 运行 `scripts/validate-runbooks.sh docs/runbooks`。
- [x] 运行 `ruby docs/superpowers/scripts/validate-yaml-unique-keys.rb ...`。
- [x] 尝试运行 `ruby docs/superpowers/scripts/validate-execution-manifest.rb docs/superpowers/agent-execution-manifest.yaml`；该校验器在当前 `main` 分支因 `branch_prefix: feature/` 提前拒绝，未修改门禁规则。

Markdown 内部链接检查和占位内容扫描也已通过。

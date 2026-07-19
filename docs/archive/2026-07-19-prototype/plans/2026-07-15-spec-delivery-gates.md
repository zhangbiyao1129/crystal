# AURA 规格交付门禁闭环修复实现计划

> **面向 AI 代理的工作者：** 必需子技能：使用 superpowers:subagent-driven-development（推荐）或 superpowers:executing-plans 逐任务实现此计划。步骤使用复选框（`- [ ]`）语法来跟踪进度。

**目标：** 消除 AURA 蓝图中会阻断 AI 自驱实现、验证与最终交付的契约冲突、执行单元遗漏和可伪造证据门禁。

**架构：** 保持 `openapi.yaml`、状态机、执行台账和校验脚本为单一事实来源。原生订单关联由创建 PaymentIntent 时的显式构建标识写入订单，并由服务端订单查询事实校验；Worker 负责周期性过期预占释放。证据门禁对每个已完成 unit 实际重放其固定 Green 命令并保存机器生成的结果摘要，外部联调仍由只读专用验证器独立确认。

**技术栈：** Markdown、YAML/OpenAPI 3.1、Ruby/Minitest、Go/Docker Compose（仅作为后续执行规格）。

---

## 文件结构

- 修改：`docs/superpowers/contracts/openapi.yaml` — 声明原生构建请求头、退款状态前置和审计 API 最小字段。
- 修改：`docs/superpowers/contracts/api-contract.md` — 补足 API 行为、原生关联和退款错误语义。
- 修改：`docs/superpowers/contracts/checkout-state-machine.md` — 指定 Worker 的预占过期循环与竞态验收。
- 修改：`docs/superpowers/contracts/schema-contract.sql` — 限制审计 JSON 快照只保存脱敏字段。
- 修改：`docs/superpowers/observability.md` — 审计访问、敏感字段、留存和验收规则。
- 修改：`docs/superpowers/execution-units.yaml` — 将过期循环、认证首登、退款非法状态及审计脱敏测试纳入有归属的 unit。
- 修改：`docs/archive/2026-07-19-prototype/plans/2026-07-14-aura-full-product.md` — 与 unit Green 目标一致的实现与验收说明。
- 修改：`docs/superpowers/templates/evidence.md` — 明确 unit evidence 与 phase 汇总 evidence 的不同来源。
- 修改：`docs/superpowers/scripts/validate-native-online.rb` — 去除不可事后写入的 EAS metadata 订单断言，安全地向订单查询提供 token 和构建关联头。
- 修改：`docs/superpowers/scripts/test_validate_native_online.rb` — 覆盖新的原生在线校验语义及不泄露 token 的调用方式。
- 修改：`docs/superpowers/scripts/validate-execution-manifest.rb` — 对 complete unit 重放其 shell-safe Green 命令、验证机器结果，且在 release 时重放全部 unit。
- 修改：`docs/superpowers/scripts/test_validate_execution_manifest.rb` — 覆盖 Green 运行器、失败结果和 evidence 清单规则。

### 任务 1：先锁定并修复原生订单关联契约

**文件：**
- 修改：`docs/superpowers/scripts/test_validate_native_online.rb`
- 修改：`docs/superpowers/scripts/validate-native-online.rb`
- 修改：`docs/superpowers/contracts/openapi.yaml`
- 修改：`docs/superpowers/contracts/api-contract.md`
- 修改：`docs/superpowers/eas-and-native-acceptance.md`
- 修改：`docs/superpowers/execution-units.yaml`

- [ ] **步骤 1：编写失败测试**

在 `test_validate_native_online.rb` 将 metadata 关联测试替换为断言：校验器源码不含 `native_test_order_id` 和 `build.fetch("metadata")`，含 `--config`、`Authorization: Bearer` 的配置文件写入及 `ensure` 清理；同时断言 OpenAPI 的 `createPaymentIntent` 和 `getOrder` 均引用 `NativeBuildId`、`NativePlatform` 参数。

```ruby
refute_includes source, 'native_test_order_id'
assert_includes source, 'Tempfile.create'
assert_includes source, '"--config", curl_config.path'
assert_equal 2, openapi.scan("$ref: '#/components/parameters/NativeBuildId'").length
assert_equal 2, openapi.scan("$ref: '#/components/parameters/NativePlatform'").length
```

- [ ] **步骤 2：运行测试验证失败**

运行：`ruby docs/superpowers/scripts/test_validate_native_online.rb`

预期：FAIL，旧校验器仍读取 `metadata.native_test_order_id`，且 OpenAPI 尚未声明两个参数。

- [ ] **步骤 3：实现最小契约和安全校验变更**

在 `openapi.yaml` 新增可选的 Web/原生联合 header parameters；原生请求必须四项成套出现，Web 请求全部省略：

```yaml
NativeBuildId: { name: X-Native-Build-Id, in: header, required: false, schema: { type: string, minLength: 1 } }
NativePlatform: { name: X-Native-Platform, in: header, required: false, schema: { enum: [ios, android] } }
NativeDeviceIdHash: { name: X-Native-Device-Id-SHA256, in: header, required: false, schema: { type: string, pattern: '^[a-f0-9]{64}$' } }
NativeIsPhysical: { name: X-Native-Is-Physical, in: header, required: false, schema: { const: true } }
```

将它们加到 `POST /checkout/payment-intent` 与 `GET /orders/{id}`。从 payment-intent body 删除 `native_build_id/native_platform`，保留订单响应的成对字段。在线校验器用 `Tempfile.create` 写入权限为 `0600` 的 curl config，内容包含认证和原生关联头；执行 `curl --config <path> <url>`，并在 `ensure` 删除临时文件。EAS 仅校验 build ID、平台、完成状态和 development/preview profile/channel；订单绑定只依据 API 响应的订单事实验证。同步 Markdown 及 U026 implementation 描述。

- [ ] **步骤 4：运行测试验证通过**

运行：`ruby docs/superpowers/scripts/test_validate_native_online.rb && ruby docs/superpowers/scripts/validate-yaml-unique-keys.rb docs/superpowers/contracts/openapi.yaml`

预期：Minitest 全绿且 YAML 唯一键校验成功。

### 任务 2：锁定退款状态、Worker 预占过期与首登认证的执行归属

**文件：**
- 修改：`docs/superpowers/contracts/openapi.yaml`
- 修改：`docs/superpowers/contracts/api-contract.md`
- 修改：`docs/superpowers/contracts/checkout-state-machine.md`
- 修改：`docs/superpowers/execution-units.yaml`
- 修改：`docs/archive/2026-07-19-prototype/plans/2026-07-14-aura-full-product.md`

- [ ] **步骤 1：增加契约自检测试**

扩展 `test_validate_execution_manifest.rb`，读取上述文本并断言：退款 endpoint summary 含可退款状态与 `INVALID_STATE`；U020 包含 `backend/cmd/worker/main.go` 并要求 `TestExpiryWorkerRunsEveryMinute`；U023 的启动说明注册 expiry loop；U011 Green 正则包含 `Test(.*LocalUser.*|.*FirstLogin.*)`。

```ruby
assert_includes openapi, "paid, in_production, shipped, delivered"
assert_includes units, "TestExpiryWorkerRunsEveryMinute"
assert_includes units, "backend/internal/order/expiry.go"
assert_includes units, "Test(ValidJWTCreatesLocalUser|RepeatedJWTDoesNotDuplicateUser|ConcurrentFirstLogin)"
```

- [ ] **步骤 2：运行测试验证失败**

运行：`ruby docs/superpowers/scripts/test_validate_execution_manifest.rb`

预期：FAIL，U020 未声明 Worker 调度，退款 summary 和 U011 Green 测试缺失。

- [ ] **步骤 3：实施最小规格变更**

退款 endpoint 写明只允许 `paid`、`in_production`、`shipped`、`delivered`，其他订单状态必须返回 `409 INVALID_STATE` 且不得调用 provider、回补库存或写 Tax transaction。U021 Green 增加 `TestRefundRejectsNonRefundableStates`。

将过期扫描的唯一调度归属设为 Worker：U020 实现 `RunExpiryOnce(ctx)` 及调度行为测试；U023 的 `main.go` 启动每分钟 ticker，调用该函数并和 outbox worker 共用上下文。U020/U023 的 files、red、implement、green 精确包含对应文件与测试。状态机写明 Worker 重启后立即执行一次扫描，随后每分钟一次；Compose 验收以可配置短 TTL 与显式 `RunExpiryOnce` 触发断言最终库存状态，避免真实等待 30 分钟。

扩展 U011：固定 JWKS/JWT 与 PostgreSQL 夹具覆盖首次有效 JWT 创建 customer、重复请求不重复创建、并发首次请求和 `/v1/me`；Green 精确运行这些测试。同步 T03/T05/T06 计划文字。

- [ ] **步骤 4：运行测试验证通过**

运行：`ruby docs/superpowers/scripts/test_validate_execution_manifest.rb && ruby docs/superpowers/scripts/validate-execution-manifest.rb docs/superpowers/agent-execution-manifest.yaml`

预期：Minitest 与 manifest 校验均成功。

### 任务 3：限制审计数据并澄清证据模板

**文件：**
- 修改：`docs/superpowers/contracts/schema-contract.sql`
- 修改：`docs/superpowers/contracts/openapi.yaml`
- 修改：`docs/superpowers/observability.md`
- 修改：`docs/superpowers/templates/evidence.md`
- 修改：`docs/superpowers/execution-units.yaml`
- 修改：`docs/archive/2026-07-19-prototype/plans/2026-07-14-aura-full-product.md`

- [ ] **步骤 1：增加文本契约自检测试**

在 `test_validate_execution_manifest.rb` 加入断言：schema 在 `audit_logs` 前有 `audit_snapshot_is_safe` 检查函数或等价 CHECK；observability 包含 `audit_logs`、`90 天`、敏感字段列表；evidence 模板含“当前 execution unit 的 `evidence`”；U024 Green 包含 `TestAuditLogRedactsSensitiveFields`。

```ruby
assert_includes schema, "audit_snapshot_is_safe"
assert_includes observability, "90 天"
assert_includes template, "当前 execution unit 的 `evidence`"
assert_includes units, "TestAuditLogRedactsSensitiveFields"
```

- [ ] **步骤 2：运行测试验证失败**

运行：`ruby docs/superpowers/scripts/test_validate_execution_manifest.rb`

预期：FAIL，当前 schema、可观测性、模板和 U024 尚未包含这些规则。

- [ ] **步骤 3：实施最小数据与证据规则**

SQL 定义 `audit_snapshot_is_safe(jsonb)`：仅允许对象型 JSON，递归拒绝键名 `recipient_name`、`line1`、`line2`、`city`、`postal_code`、`phone`、`email`、`token`、`client_secret`、`upload_url`、`presigned_url` 及其大小写变体；对 `audit_logs.before/after` 加 CHECK，允许 NULL。`AuditLog` API 继续不输出快照；明确 `/admin/audit-logs` 仅 admin 可读。可观测性规定审计快照只能保存白名单业务字段、仅 admin、默认保留 90 天并由 T08 清理任务验证。U024 测试拒绝/脱敏敏感字段，并断言 operator 和 customer 不能读取审计列表。

模板将 unit 文件定义为“当前 execution unit 的 `evidence` 全部逐项勾选”；增加独立“阶段汇总 evidence”段落，说明仅 `docs/evidence/<Txx>.md` 勾选该 task 的 `required_evidence`，且引用 `evidence_from_units`。不得将两者混用。

- [ ] **步骤 4：运行测试验证通过**

运行：`ruby docs/superpowers/scripts/test_validate_execution_manifest.rb && ruby docs/superpowers/scripts/validate-yaml-unique-keys.rb docs/superpowers/contracts/openapi.yaml`

预期：Minitest 全绿，YAML 唯一键校验成功。

### 任务 4：将完成证据改为可重放机器结果

**文件：**
- 修改：`docs/superpowers/scripts/test_validate_execution_manifest.rb`
- 修改：`docs/superpowers/scripts/validate-execution-manifest.rb`
- 修改：`docs/superpowers/templates/evidence.md`
- 修改：`docs/superpowers/execution-units.yaml`

- [ ] **步骤 1：编写失败测试**

为 validator 新增 Minitest：用临时 evidence 写入 `## Green 与回归` 和伪造 `退出码：0`，但 machine result 文件缺失或其 `command_sha256` 不匹配，预期 validator 非零；为真实绿测创建临时 result JSON（`unit_id`、`green_command`、`command_sha256`、`exit_code: 0`、`executed_at_utc`）后预期通过。测试在 `Dir.mktmpdir` 内建立独立 git 仓库夹具（含 validator、manifest、execution-units、plan 与最小 openapi），通过 `AURA_VALIDATION_BASE` 指向夹具基线提交隔离证据结构与重放校验。

```ruby
result = { unit_id: "U001", green_command: "ruby -e 'exit 0'", command_sha256: Digest::SHA256.hexdigest("ruby -e 'exit 0'"), exit_code: 0, executed_at_utc: "2026-07-15T00:00:00Z" }
File.write(result_path, JSON.generate(result))
```

- [ ] **步骤 2：运行测试验证失败**

运行：`ruby docs/superpowers/scripts/test_validate_execution_manifest.rb`

预期：FAIL，旧 validator 不读取 `docs/evidence/results/<unit-id>.json`，伪造 Markdown 仍可能通过。

- [ ] **步骤 3：实施可重放 Green 门禁**

在 validator 增加 `validate_green_result!`：读取 `docs/evidence/results/<unit-id>.json`，校验 JSON 完整字段、unit ID、Green 命令原文、SHA-256、UTC ISO-8601 时间和零退出码；再由 `replay_green_at_commit!` 在 `implementation_commit` 的 detached `git worktree` 中实际重放该 unit 的 Green 命令，非零即拒绝 complete/release。重放在独立检出中进行，任何路径都无法跳过；缺失结果文件或字段不匹配即失败。对 U026 的外部环境命令，保留专用在线校验器：缺失授权变量必须 `blocked_external`，不得伪造 complete。

模板新增机器结果文件字段和内容要求，说明由 runner 生成、不得手写；将固定的 Green command 原样写入 `green_command`。执行台账为每个 unit 增加 `green_result: docs/evidence/results/<unit-id>.json`，并把该路径加入 validator whitelist。release 校验对所有 complete unit 重放其命令，并要求对应结果存在。

- [ ] **步骤 4：运行测试验证通过**

运行：`ruby docs/superpowers/scripts/test_validate_execution_manifest.rb && ruby docs/superpowers/scripts/validate-execution-manifest.rb docs/superpowers/agent-execution-manifest.yaml && ruby docs/superpowers/scripts/test_validate_native_online.rb`

预期：全部 Minitest 和当前 planned manifest 校验成功；不运行 release，因为所有 unit 仍为 planned。

### 任务 5：全量一致性验证与审查循环

**文件：**
- 修改：仅在前四项验证暴露的同一契约文件中进行最小修正。

- [ ] **步骤 1：运行文档和校验器验证**

运行：

```bash
ruby docs/superpowers/scripts/validate-yaml-unique-keys.rb \
  docs/superpowers/agent-execution-manifest.yaml \
  docs/superpowers/execution-units.yaml \
  docs/superpowers/contracts/openapi.yaml
ruby docs/superpowers/scripts/test_validate_execution_manifest.rb
ruby docs/superpowers/scripts/test_validate_native_probe.rb
ruby docs/superpowers/scripts/test_validate_native_flow.rb
ruby docs/superpowers/scripts/test_validate_native_online.rb
ruby docs/superpowers/scripts/validate-execution-manifest.rb docs/superpowers/agent-execution-manifest.yaml
```

预期：所有命令退出码为 0；manifest 显示 9 tasks 与更新后的 unit 数量有效。

- [ ] **步骤 2：执行两视角独立审查**

并行审查 A：追踪 `spec → plan → execution-units → validator`，寻找仍会使 AI 无法按顺序实现或验证的冲突。

并行审查 B：追踪 API、状态机、SQL、审计、外部联调与 release gate，寻找安全、验收或可复现性缺口。

预期：每项发现须有文件、行号、失败场景和最小修复建议；主进程只修复经复核成立的问题，随后重复本任务直至两个审查均无有效问题。

- [ ] **步骤 3：检查变更边界**

运行：`git diff --check && git diff -- docs/superpowers`

预期：没有空白错误；只包含本计划列出的文档和校验器变更；不执行 commit、push、MR、部署或外部服务器操作。

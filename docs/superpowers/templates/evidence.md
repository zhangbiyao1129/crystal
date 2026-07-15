# <TASK-ID> 执行证据

- 基线提交：
- 执行者：
- 开始/结束 UTC：
- 提交顺序：激活后先提交仅含失败测试的 `red_commit`，确认固定 `red_command` 在该提交非零且输出包含 `red_assertion`；随后才提交 `implementation_commit`。
- 修改文件：

## Red

```text
命令：
退出码：
关键失败断言：
```

## Green 与回归

```text
命令：
退出码：
通过测试数：
```

## 机器 Green 结果

- 结果文件：`docs/evidence/results/<unit-id>.json`
- 生成方式：由执行器在固定 Green 命令成功后生成，禁止手写或复用其他 unit 的结果。
- 必填 JSON 字段：`unit_id`、`red_command`、`red_exit_code`（必须非零）、`red_assertion`、`green_command`、`command_sha256`、`tested_commit`、`exit_code`（必须为 `0`）、`executed_at_utc`、`executor_id`、`reviewer_id`、`reviewer_command`、`reviewer_result`（必须为 `PASS`）、`reviewer_commit`。`executor_id` 与 `reviewer_id` 必须不同；`tested_commit` 必须等于该 unit 的 `implementation_commit`；`reviewer_commit` 必须包含 `tested_commit`；生成 result 时工作区必须干净。
- evidence commit 内 ledger 的 `evidence_commit` 固定写 `PENDING`；唯一单父 completion attestation 再把它写为父提交 SHA，避免提交哈希自引用。

## 独立复核

- 复核者：
- 使用的命令：
- 结论：PASS / FAIL
- 未覆盖风险：

## 必填证据清单

每一项必须与当前 execution unit 的 `evidence` 同名，并使用 `- [x] <证据名>` 标记。未选中、缺少命令、非零退出码或复核 FAIL 均不得将 unit 标为 `complete`。阶段汇总文件 `docs/evidence/<Txx>.md` 单独勾选 manifest 中该任务的 `required_evidence`，并引用 `evidence_from_units`；不得将两类清单混用。

- [ ] <required_evidence_name>

## 外部阻断（仅 blocked_external）

- blocker：
- needed_from_user：
- offline_work_remaining：

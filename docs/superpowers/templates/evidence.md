# <TASK-ID> 执行证据

- 基线提交：
- 执行者：
- 开始/结束 UTC：
- manifest 状态变更：`planned → active → complete|blocked_external`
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

## 独立复核

- 复核者：
- 使用的命令：
- 结论：PASS / FAIL
- 未覆盖风险：

## 必填证据清单

每一项必须与 manifest 中当前任务的 `required_evidence` 同名，并使用 `- [x] <证据名>` 标记。未选中、缺少命令、非零退出码或复核 FAIL 均不得将任务标为 `complete`。

- [ ] <required_evidence_name>

## 外部阻断（仅 blocked_external）

- blocker：
- needed_from_user：
- offline_work_remaining：

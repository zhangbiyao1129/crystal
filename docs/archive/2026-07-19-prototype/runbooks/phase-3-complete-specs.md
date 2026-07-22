# Phase 3 — 补规格空白

触发式阶段：不是一次性任务，而是 Phase 2 中每当某 unit 的规格不足以实现时就地补全。与 Phase 2 交织进行。

## 触发条件

实现某 unit 时，发现其相关的 spec / plan / contract 存在下列任一情况即触发：

- 占位符：`待定`、`TODO`、未完成章节。
- 模糊：需求可被两种方式理解（例如某字段的取值范围、某错误码的触发条件未写明）。
- 矛盾：spec 与 contract 或 execution-units 之间不一致（例如 openapi 声明的字段与 schema 或 green 测试名对不上）。

## 补全动作

1. 定位缺口所在文件与行（`docs/superpowers/` 下的 specs/plans/contracts）。
2. 就地补全：
   - 占位符 → 改为明确内容。
   - 模糊需求 → 选定一种写法并写明，不留两义。
   - 矛盾 → 以单一事实来源对齐：API 以 `contracts/openapi.yaml`，状态流转以 `contracts/checkout-state-machine.md`，数据以 `contracts/schema-contract.sql`，执行归属以 `execution-units.yaml` 与校验脚本为准。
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
- release 门禁能跑：
  ```bash
  ruby docs/superpowers/scripts/validate-execution-manifest.rb \
    docs/superpowers/agent-execution-manifest.yaml --release
  ```
  要么通过，要么仅因 `blocked_external` unit 卡住（此时记录待用户提供的外部凭据，属预期阻塞而非缺陷）。

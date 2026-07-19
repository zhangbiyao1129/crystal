# AURA 文档索引

文档按“当前可执行内容”和“原型历史记录”分开。

## 当前文档

| 文档 | 用途 |
|---|---|
| [测试环境部署](deployment.md) | ThinkPad 初版测试环境的同步、构建、启动、验收和回滚 |
| [生产部署 Runbook](runbooks/deploy.md) | 生产类发布前置条件和发布步骤 |
| [回滚 Runbook](runbooks/rollback.md) | 版本和数据库回滚边界 |
| [恢复 Runbook](runbooks/restore.md) | 备份校验与数据库恢复演练 |
| [故障处理 Runbook](runbooks/incident.md) | 分级、排查、升级和复盘 |
| [里程碑](superpowers/milestones.md) | 当前产品和交付状态摘要 |
| [工具链](superpowers/toolchain.md) | 固定版本和初始化命令 |
| [部署前置条件](superpowers/deployment-prerequisites.md) | 生产资源、凭据和外部验收前置条件 |

## 契约与验证

| 路径 | 用途 |
|---|---|
| `superpowers/contracts/` | API、数据、订单状态和自动化契约 |
| `superpowers/agent-execution-manifest.yaml` | 任务和 release gate |
| `superpowers/execution-units.yaml` | execution unit 机器台账 |
| `evidence/` | 单元和阶段验证证据，路径由 validator 固定 |
| `superpowers/scripts/` | manifest、原生验收、Provider 和 YAML 校验器 |

## 归档

[原型阶段归档索引](archive/2026-07-19-prototype/README.md)

归档文档用于追溯设计和实施过程，不作为当前实现或部署的操作入口。

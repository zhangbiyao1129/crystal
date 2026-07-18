# M4 非支付收口设计

## 1. 背景

M4 的订单、库存、原生证明、Webhook、过期释放、履约与退款代码已经进入主线，但现有证据仍主要覆盖单元测试和早期 M1-M3 集成测试。当前没有真实支付供应商环境，因此本次只收口不依赖真实支付供应商的部分，不能把支付供应商端到端结果标记为已验证。

本设计文档补齐以下两类缺口：

1. 对 SQL 持久化路径补充可重复执行的验证，覆盖真实数据库事务、幂等和状态边界。
2. 将代码、测试、ThinkPad 执行记录和 M4 里程碑台账对齐，明确 provider boundary 与 `provider_not_run` 的边界。

## 2. 目标

- 验证 U017-U021 在 SQL 真实路径上的关键行为：
  - 商品库存扣减、释放与并发边界；
  - 发货单创建与查询；
  - 原生证明的 nonce、过期、重放与事务写入；
  - Webhook 事件幂等、状态推进与重试边界；
  - 订单过期释放；
  - 履约创建、退款创建、退款回调与对账状态推进。
- 在 ThinkPad 上使用隔离的 PostgreSQL 测试资源执行验证，不触碰已有服务、容器、网络和数据卷。
- 生成可追溯的证据文件，记录 commit、命令、退出码、测试范围和清理结果。
- 重新索引代码库并用节点/边关系复审入口、服务、仓储和测试覆盖关系。

## 3. 非目标

本次不执行以下真实供应商操作：

- Stripe PaymentIntent 真实创建、确认或支付成功回调；
- Stripe Tax 真实税务计算；
- 真实在线 Webhook 签名接收；
- 真实退款供应商调用；
- 移动端 PaymentSheet、Apple/Google Pay、App Attest 真实设备证明。

这些内容只能记录为 `provider_not_run` 或 `device_not_run`，不能以 fake provider 或本地 HTTP 调用冒充供应商通过。

## 4. 方案

### 4.1 测试层次

保留现有单元测试和 M1-M3 集成测试，在 `backend/tests/integration` 增加 M4 SQL closeout 测试。测试通过现有测试基础设施启动隔离 PostgreSQL，使用真实 schema 和 SQL repository/service，避免只测试内存实现。

专项测试按业务边界组织：

- `inventory_shipping`：库存预留、释放、并发冲突和发货单持久化；
- `native_attestation`：nonce 创建、成功消费、过期拒绝、重放拒绝和事务回滚；
- `webhook_refund`：事件幂等、重复事件、退款状态推进和对账边界；
- `expiry_fulfillment`：订单过期释放、履约创建和退款入口。

涉及供应商的调用使用明确的 fake boundary，仅验证本地状态机、事务和幂等行为；fake 不代表外部供应商成功。

### 4.2 证据格式

每个 execution unit 的证据至少包含：

- 代码提交 SHA；
- 测试文件和测试名称；
- ThinkPad 执行命令；
- 退出码；
- 隔离资源名称及清理结果；
- 未执行的真实 provider/device 项；
- 独立复审结论或剩余风险。

T05 的结论只有在 U017-U021 的非支付证据完整后才能关闭。真实支付供应商证据继续保留为未执行项，不阻塞本次非支付收口，但也不宣称 M4 的支付供应商端到端完成。

## 5. 验收标准

1. `go test ./... -count=1` 在 ThinkPad 隔离副本中通过。
2. M4 定向测试、Race 和 Vet 在 ThinkPad 通过。
3. PostgreSQL 集成测试只使用本次创建的隔离资源，并在结束后清理。
4. U017-U021、T05、execution manifest 和 milestones 的状态与实际证据一致。
5. 代码图谱重新索引成功，复审不再发现已知 SQL 路径缺口。
6. `main` 合并后推送的远端 SHA 与本地合并提交一致。


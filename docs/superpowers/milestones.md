# AURA Crystal 当前里程碑

更新日期：2026-07-19

## 当前结论

初版原型已经完成并部署到 ThinkPad 隔离测试环境。当前可以验收 Web 商城、运营后台、
Go API、Worker、PostgreSQL 和 Compose 启动链路。

当前状态分为三类：

1. **原型已交付**：Web 页面、后台页面、API、数据库、Worker、基础移动端和测试部署。
2. **代码路径已具备但未做真实外部验收**：Stripe、Stripe Tax、R2、Resend、Expo Push、
   App Attest、Google Play Integrity、EAS 和真机流程。
3. **正式发布未开始**：生产域名、生产凭据、告警接收端、正式备份目标和维护窗口仍未确认。

机器可读状态仍以以下文件为准：

- `docs/superpowers/agent-execution-manifest.yaml`
- `docs/superpowers/execution-units.yaml`
- `docs/evidence/`

## 已交付能力

- Web 商城和运营后台可构建、可渲染。
- API 提供认证、商品、设计、报价、购物车、订单、库存、管理和健康检查。
- PostgreSQL migration、事务、幂等、库存预占、审计和 Outbox 基础已实现。
- Worker 支持任务领取、重试、退避和死信。
- Expo 客户端保留登录、设计、购物袋、订单、Push 和原生验收基础代码。
- ThinkPad 已运行 Frontend、API、Worker、PostgreSQL 和 Caddy。

## 当前测试入口

- Frontend：`http://192.168.188.20:13000/admin`
- API readiness：`http://192.168.188.20:18080/readyz`
- 部署手册：`docs/deployment.md`

## 外部阻断

以下事项不能用本地 mock 或页面渲染替代：

- Stripe 支付、税费、Webhook 和退款在线链路。
- R2 对象存储、Resend 邮件和 Expo Push 真实投递。
- iOS/Android 真机登录、attestation、PaymentSheet 和 Push 收件。
- EAS 构建、商店账号、正式 DNS、生产凭据和生产备份目标。
- 独立 reviewer 和最终 release gate。

## 下一步

1. 继续用 ThinkPad 完成后台页面与真实 API 的逐页联调。
2. 准备非生产 Provider 和真机资源，补真实外部验收。
3. 外部链路通过后，再执行备份恢复、告警和生产发布前置检查。
4. 所有 release gate 通过并获得授权后，才安排生产发布。

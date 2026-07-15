# Web 商业流程验收契约

U027 不得只依赖现有渲染快照测试。必须新增 `tests/web-commerce-flow.test.mjs`，使用生成的共享 API client 和本地 mock server，验证：未登录保存设计跳转登录；登录后保存设计调用 `POST /designs` 并恢复原路由；购物袋通过 `PUT /cart` 发送多个 `quote_ids`；checkout quote 发送地址并展示服务端税费/运费；重复提交复用同一个 Idempotency-Key；网络错误展示服务端 `error.message` 与重试入口。测试必须断言没有手写业务 API URL。

U027 Green 命令为 `npm test && npm run build`，其中 `npm test` 必须实际发现并执行该文件；若测试运行器未自动包含它，Green 必须显式执行 `node --test tests/web-commerce-flow.test.mjs`。`web_flow` 和 `web_tests` 只能在该行为测试通过后写入 evidence。

测试使用的 mock server 不得访问真实凭据或生产 API；测试 fixture 必须覆盖 API client 请求方法、路径、请求体和幂等键。构建和测试失败必须阻断 U027，不得以现有页面渲染通过替代商业流程通过。

- web_contract_version: 1
- owner: AURA delivery gate

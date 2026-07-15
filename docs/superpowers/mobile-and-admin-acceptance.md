# 移动端、Web 与后台验收规格

所有数据页必须使用生成的 API client；禁止直接拼接业务 API URL。加载时显示骨架或进度，空态必须提供下一步操作，网络失败显示服务端 `error.message` 和“重试”，不得吞掉错误。未登录用户仅可浏览商品；进入保存设计、购物袋、结账、订单时跳转登录，成功后返回原页面。

| 端 | 路由/页面 | 必须显示和操作 | 验收断言 |
|---|---|---|---|
| Expo | `(auth)/sign-in` | Apple、Google、邮箱验证码入口；provider 不可用显示“暂不可用” | 真机登录后 `/me` 返回用户且回跳原路由 |
| Expo/Web | 设计器 | 1–3 种商品、珠径、手围、每种 bead_count、报价按钮 | 停用商品不可选；非法数量不发请求；报价金额只读 |
| Expo/Web | 购物袋/地址 | quote、地址表单、税、运费、总额、过期状态 | 先保存地址，再以 `cart_id` 与 `shipping_address_id` 调用 POST `/checkout/quote` 创建或替换结账状态中的独立 `checkout_quote_id`；不得修改购物袋中 design quote 集合或将 checkout quote 传给 PUT `/cart`；过期 quote 不可付款 |
| Expo | PaymentSheet | 订单总额、Stripe PaymentSheet、付款中禁用重复提交 | 同一点击流程复用 idempotency key；失败不创建 paid 订单 |
| Expo/Web | 订单详情 | 状态、成交金额、地址（仅本人）、承运商/追踪号 | 换用户或匿名请求为 403/401；刷新能反映 webhook 后状态 |
| Web 管理端 | `/admin/stones` | 商品、已验证图片、售价、启用状态、库存 | operator 可操作；customer 为 403；未完成上传不可保存；改价关闭旧价格区间后创建新记录；每次保存产生审计记录 |
| Web 管理端 | `/admin/orders` | 订单状态、录入承运商/追踪号；仅 admin 显示退款入口，operator 隐藏退款操作 | 仅允许 paid→in_production、shipment 驱动 in_production→shipped、shipped→delivered；发货后顾客可见追踪号；退款仅 admin 可提交且必须选回补策略和原因 |
| Web 管理端 | `/admin/users` | 用户、角色变更和审计记录列表 | 仅 admin 可访问；角色变更有原因和审计；operator 无法升权 |
| Web 管理端 | `/admin/shipping` | 当前美国运费、新名称/金额/原因和历史审计 | operator/admin 可原子替换；任何时刻仅一条 active US 费率；customer 为 403 |

发布构建：`app.json` 固定 `ios.bundleIdentifier` 与 `android.package`；`eas.json` 必须定义 `development`、`preview`、`production` 三个 profile。双端必须按 [eas-and-native-acceptance.md](eas-and-native-acceptance.md) 使用 development/preview 原生构建完成登录、PaymentSheet、订单刷新和 Push 验收；Expo Go 或 BLOCKED 文本不能通过 release gate。App Store/Play 提交不是 T08 的自动行为，只有用户书面授权后才执行。

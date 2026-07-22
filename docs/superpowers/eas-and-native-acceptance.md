# 原生构建与移动端发布验收

## 必需配置

`apps/mobile/app.json` 必须固定 `ios.bundleIdentifier=com.aura.crystal`、`android.package=com.aura.crystal`、Clerk 回调 scheme、EAS project ID；EAS project ID 由 `AURA_EAS_PROJECT_ID` 注入验收环境并与 `build:view` 返回值严格比较，Stripe 原生配置也必须固定。`apps/mobile/eas.json` 必须包含 `development`、`preview`、`production` 三个 profile。证据只能记录 project ID、build ID、bundle/package 和构建渠道，不得记录证书、私钥、Token 或 secret。

## 双端验收矩阵

U003/U026 必须使用 development 或 preview 原生构建，不得使用 Expo Go。平台必测 provider 矩阵固定为：

| 平台 | 必测 provider | 说明 |
|---|---|---|
| iOS | Apple、Google | 两者都必须在 iOS 原生构建中 PASS。 |
| Android | Google | Android 不把 Sign in with Apple 作为原生 provider；如未来增加 Android Apple Web OAuth，必须另行定义回调和验收。 |
| 任一平台 | Email | 邮箱验证码至少在一个 development/preview 原生构建中 PASS；不能替代平台必测 provider。 |

U003 只记录登录探针：平台、provider、设备非敏感标识、应用 build ID、EAS build UUID、服务端 `native_login_probes.public_id`、channel 和登录结果。U026 在完成支付和订单刷新后，另外记录订单公开 ID与每个平台 `push_delivery_receipts.public_id`；在线证据必须分别保存 `*_eas_build_id`（仅用于 EAS `build:view`）与 `*_app_build_id`（用于 API 原生关联 header），不得混用。登录 PASS 必须由服务端登录 probe verification 返回，Push PASS 必须由 Expo ticket 与 receipt 均为 `ok` 且真机收件确认的 delivery verification 返回；Markdown 自报不能满足门禁。不得记录支付 `client_secret`。

## 外部阻断

缺少 Apple/Google 开发者签名、Clerk callback、Stripe 原生配置或 EAS 构建权限时，U003/U026 必须标记 `blocked_external`，并填写 `blocker`、`needed_from_user`、`offline_work_remaining`。BLOCKED 文本、Web 页面、Expo Go、模拟器截图或格式正确的 Markdown 均不能满足 `ios_flow`、`android_flow` 或 release gate。

## 验收命令

```bash
cd apps/mobile
npm ci
npx expo config --type public
npm test -- --runInBand auth-design checkout-orders
```

EAS 构建命令需要外部账号和签名环境，只在用户提供相应授权后执行：

```bash
npx eas build --profile development --platform ios
npx eas build --profile development --platform android
```

独立复核者必须检查平台 provider 矩阵、build ID、运行客户端测试，并确认 API 订单状态与服务端 evidence 一致。任一平台必测 provider 未通过时，release gate 必须保持阻断。App Store 和 Google Play 提交仍须用户单独书面授权。

- native_acceptance_contract_version: 2
- date: 2026-07-15
- required_matrix: iOS(Apple+Google), Android(Google), Email(any one platform)

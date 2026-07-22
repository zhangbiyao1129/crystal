# 发布前外部前置与责任边界

下表未填时，AI 仍可完成离线工程、测试和 Compose 演练；不得声称已经部署或完成真实联调。真实值只存放在受管密钥系统或部署环境，绝不写入仓库。

| 项目 | 所有者需提供/确认 | 验收时由 AI 记录的非敏感证据 |
|---|---|---|
| 服务器 | Linux 主机、SSH 授权、CPU/内存/磁盘、私网防火墙 | 主机名别名、Docker 版本、80/443 开放结果 |
| 域名与 DNS | API/Web 域名、DNS 管理权限或记录值 | Caddy 获证书后的域名和健康检查 URL |
| 镜像交付 | 私有 registry 地址和推送授权 | image tag 与 digest，不含凭据 |
| Clerk | 测试/生产实例、issuer、audience、回调 URL | issuer/audience 的变量名与 JWKS 探针结果 |
| Stripe | 测试/生产账户、webhook endpoint 和签名密钥 | event ID、签名回放结果，不含 secret |
| Resend/R2 | 发件域、桶名、区域、`AURA_R2_PUBLIC_BASE_URL`、最小权限凭据 | 健康探针、对象键前缀和公开资产域名 |
| Apple/Google | Bundle ID/package、OAuth client、商店组织权限 | 原生登录截图与 provider 配置已就绪标记 |
| 首次运营引导 | 首位管理员的 Clerk user ID、管理员邮箱、初始美国运费（美分）与审批人 | bootstrap 命令的 exit 0、审计记录 ID、无第二 active rate |
| 备份 | R2/S3 备份桶、KMS 或加密密钥托管、保留期 | 演练日期、迁移版本、订单计数校验 |

生产 Compose 只有 `caddy` 暴露 `80:80` 与 `443:443`，`AURA_PUBLIC_HOSTNAME` 必须配置为真实 API 域名后才会由 Caddy 自动申请 HTTPS。PostgreSQL 仅位于内部 network，备份每天一次、保留 30 天；每月至少一次恢复到空实例并验证迁移版本、订单数和抽样订单总额。部署、DNS 修改、生产迁移、退款、商店提交均须用户明确授权。

首位管理员和初始运费不是 HTTP 接口，也不由普通登录自动赋权。开发或演练终端仅在已获用户授权后，从仓库 `backend/` 目录执行 `AURA_BOOTSTRAP_CONFIRM=bootstrap-admin AURA_BOOTSTRAP_ADMIN_CLERK_USER_ID=<非敏感 Clerk 用户 ID> AURA_BOOTSTRAP_ADMIN_EMAIL=<管理员邮箱> go run ./cmd/bootstrap-admin`，以及 `AURA_BOOTSTRAP_CONFIRM=bootstrap-shipping-rate AURA_BOOTSTRAP_SHIPPING_RATE_CENTS=<整数美分> go run ./cmd/bootstrap-shipping-rate`；生产 Compose 必须提供同名、`profiles: [bootstrap]` 的一次性服务并运行对应 `/bootstrap-*` 二进制。初始费率名称固定为 `Standard US Shipping`。命令发现不匹配的既有管理员或有效费率必须非零退出；同参数重复执行才可成功。环境变量值和审计证据均不得包含 access token、密码或密钥。

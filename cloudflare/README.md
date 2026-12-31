# Cloudflare 浏览器授权镜像

可选镜像 nodehub:0.1.16-cloudflare 随附 Node.js 和固定为 1.4.0 的 Cloudflare 官方 cf CLI。普通镜像继续使用 scratch 和 Go 单程序。两种镜像使用相同程序、数据库与管理界面，各自只运行一个容器。选择 DNS → Cloudflare 浏览器授权后，安装器自动切换镜像。

首次安装打开 CLI 显示的 Cloudflare 官方设备授权链接，核对设备代码，登录并确认权限。官方 CLI 负责设备授权、凭据保存与刷新。NodeHub 请求 zone:read、dns_records:edit，由 CLI 添加 offline_access。用户无需自行创建 API 令牌或粘贴凭据。首次登录和权限确认由账号持有人完成。拒绝、超时、网络错误或域名不属于该账号时，安装器保留原部署。

授权范围由 Cloudflare 确认页决定。OAuth 权限可能覆盖该账号中的多个区域。NodeHub 的调用只接受所选域名的 ACME TXT 记录，创建、精确匹配清理，不修改 A、AAAA、CNAME 或代理开关。希望云端权限严格限定为单个区域的用户，可以选择菜单 t，创建该区域的 API 令牌。

官方 CLI 的授权文件位于项目受限目录中的 oauth 子目录。目录为 0700，由容器用户 10001 所有。此模式需要可写挂载，以便保存刷新的凭据。容器根文件系统仍只读，不挂载 Docker socket，不启动额外监听端口。CLI 遥测关闭，服务端调用不继承宿主机密钥或 Node.js 注入变量。其他 DNS 服务商和手动令牌继续只读挂载。

正常升级、重启、续期和同域名改端口沿用授权。更换账号、撤销或重新授权可进入 nh → e → 6。重新授权在新目录完成后再切换，旧授权保留在原目录供回退。需要彻底撤销时，在 Cloudflare 官方账号安全设置中撤销对应 CLI 授权，同时清理确认不再使用的受限目录。数据库备份不包含此目录。

依赖通过 package-lock.json 固定，镜像使用 npm ci 安装。CLI 及其依赖的许可证保留在 node_modules 中。Cloudflare cf 采用 MIT OR Apache-2.0，Node.js 和 Alpine 的组件许可随基础镜像提供。

## 官方资料

- https://developers.cloudflare.com/api/tooling/auth/login/
- https://github.com/cloudflare/cf
- https://github.com/cloudflare/cf/blob/main/packages/cli/telemetry.md

安装器与测试不会向项目维护者转发凭据。设备授权和 DNS 请求直接发往 Cloudflare，证书申请直接发往配置的 CA。

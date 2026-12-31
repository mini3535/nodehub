# NodeHub

把自建节点转换为 Clash Verge Rev、OpenClash 等客户端可用的配置，或为每台设备生成能单独撤销的订阅链接。自托管版还能监控 Linux 主机、编排多跳链路，给家人或团队成员分配各自的订阅。

**v0.1.15** · 中文界面 · 单管理员与独立订阅用户 · Go 单进程 · SQLite · Apache-2.0

[在线转换](https://mini3535.github.io/nodehub/#subscribe) · [Docker 离线安装包](https://github.com/mini3535/nodehub/releases/download/v0.1.15/nodehub-v0.1.15-docker.zip) · [全部下载](https://github.com/mini3535/nodehub/releases/latest) · [部署指南](docs/DEPLOY.md)

| 想要做什么 | 选择 |
| --- | --- |
| 把自建节点转成 Clash YAML、sing-box JSON 或通用分享链接 | [打开浏览器版](https://mini3535.github.io/nodehub/)，直接粘贴节点或拖入文件。转换在浏览器内完成，加载后可断网使用，输入内容不上传 |
| 给 Clash Verge Rev、OpenClash 等生成订阅网址 | [在线生成订阅链接](https://mini3535.github.io/nodehub/#subscribe)，填入自己的 NodeHub 面板地址，确认后到面板生成并复制。需要 v0.1.14 或更新版本 |
| 保存节点、读取 HTTPS 订阅、签发设备链接或定期更新客户端配置 | 在自己的服务器上运行[完整面板](docs/PANEL.md)。每台设备可单独撤销授权 |
| 多跳链路、探针监控、用户自助领取订阅 | 登录自托管面板，使用「链式代理」「探针中心」「用户与访问」 |

## 在线生成订阅链接

1. 打开[在线转换](https://mini3535.github.io/nodehub/#subscribe)，粘贴节点或拖入文件。选择 OpenClash / Mihomo、Clash Verge Rev 或其他客户端。
2. 填写自己控制的 **NodeHub 面板首页**，例如 `https://panel.example.org:18443/`。点击「生成订阅链接」，核对目标地址和有效节点数，确认后打开面板。
3. 在新页面登录管理员账号，核对节点、设备和有效期，点「生成订阅链接」。复制网址到 OpenClash「配置订阅」，或导入 Clash Verge Rev。手机可点「显示二维码」。

**还没有面板**时，选「配置文件」可离线下载，或点「复制节点链接」直接导入支持该协议的客户端。持续更新的订阅需要一台在线的服务器。[部署面板](#快速开始)后即可使用。直接登录自托管面板也能完成全部转换和签发。

[网页转换示例](docs/images/browser.png) · [面板接收与常见问题](docs/PANEL.md#从在线转换页接收节点)

## 快速开始

在 **Linux 服务器** 的网页终端或 SSH 登录后执行。需要 Docker Engine 28+、Docker Compose v2 插件、curl 和 sha256sum，支持 AMD64 与 ARM64。

```sh
curl -fsSL --retry 3 https://raw.githubusercontent.com/mini3535/nodehub/main/install.sh -o ~/nodehub-install.sh
sh ~/nodehub-install.sh
```

安装入口会下载并校验最新正式版。首次安装选择入口，已有标准实例会进入原目录和同一个管理菜单。

| 选择 | 最终浏览器地址示例 | 准备条件 |
| --- | --- | --- |
| 1 · IP 或域名加 HTTP 端口 | `http://192.168.1.10:8969/` | 无需证书，端口可改。仅供限制来源的可信网络 |
| 2 · 已有 HTTPS 反代 | `https://panel.example.org:8443/` | 在已有宝塔、1Panel、Nginx 或 Caddy 中配置证书和站点 |
| 3 · 独立 HTTPS 端口 | `https://panel.example.org:18443/` | 自动申请并续期，或使用已有证书。支持自选端口 |
| 4 · 免自有域名 HTTPS | `https://设备名.网络名.ts.net:8443/` | 自己的 Tailscale 账号，完成设备登录和 Funnel 授权 |

**想免填 DNS 令牌**，能在宝塔、1Panel、Nginx 或 Caddy 配置 HTTPS 站点时，选 `2`。独立端口也可选 `3 → 2` 导入已有证书，或选 `3 → 1`，通过公网可直达的空闲 80 或 443 自动签发。

**80、443 都被占用，且需要独立自动签发**，选 `3 → 1 → 3`，通过 Cloudflare、阿里云 DNS、腾讯云 DNSPod 或华为云 DNS 验证。选 Cloudflare 可用[权限模板和端口说明](docs/DEPLOY.md#cloudflare-首次授权)。开启橙云时优先使用空闲的 `8443` 等受支持端口。正常升级与续期沿用已保存的授权。

**安装完成**后，在浏览器打开显示的网址。首次设置运行 `nh` 选 `k` 查看一次性密钥，在网页设置管理员密码。已有管理员使用 `admin` 和原密码。HTTP 会明文传输登录信息和配置，请限制来源或选择 HTTPS。

**下次怎么打开**，直接使用浏览器收藏的网址。服务器终端输入 `nh` 可再次查看网址与管理菜单，无需记住目录。选 `u` 原地升级，`c` 更换入口，`a` 只改端口，`e` 管理证书，`p` 查看反代配置，`d` 诊断，`v` 恢复上次入口。回车只查看状态，不重建服务。账号、节点和原设备授权保留，关闭终端后服务继续运行。

安装器独立保存管理脚本，`nh` 被占用时尝试 `nhub`，无法创建时显示完整命令。删除最初下载的安装脚本不会影响快捷命令。预构建 Docker 镜像随发行版提供，服务器无需现场编译。SQLite 和主密钥持久化在原命名卷中，不需要额外数据库服务。

[部署结构与四种入口](docs/DEPLOY.md#部署结构) · [原地升级](docs/DEPLOY.md#升级现有部署) · [离线部署](docs/DEPLOY.md#docker-离线安装包) · [备份与恢复](docs/BACKUP.md)

## 自托管界面

打开面板默认进入「订阅转换」。填入节点、选择客户端，直接下载配置或生成订阅链接。预览出现在同一张工作区下方，可收起或放大。手机底部固定「工作台、转换、节点、订阅、更多」，高级筛选按需展开。切页后可回到当前草稿，刷新或退出会清空。

![订阅转换](docs/images/convert.png)

[手机转换](docs/images/convert-mobile.png) · [签发链接](docs/images/link.png) · [节点列表](docs/images/nodes.png) · [卡片视图](docs/images/cards.png) · [工作台](docs/images/overview.png) · [深色主题](docs/images/dark.png)

### 管理服务器、链路和用户

- [探针中心](docs/PANEL.md#接入-linux-探针)为每台 Linux 主机生成独立的 Compose 或 JSON 配置，接入后可在网页查看 CPU、内存、磁盘、运行时间和最近 120 次采样。
- [链式代理](docs/PANEL.md#链式代理)可以把 2–6 个节点按顺序组合为一条链路，预览并下载 Mihomo 完整配置或 sing-box JSON，也能通过订阅持续分发。
- [用户与访问](docs/PANEL.md#用户与访问)为每个账号分配订阅、到期时间和设备数量。用户从同一网址登录，在「我的订阅」自助生成、重发和撤销链接。

![链式代理](docs/images/chains.png)

[手机探针中心](docs/images/probes-mobile.png) · [订阅用户管理](docs/images/users.png) · [我的订阅](docs/images/portal-mobile.png)

[面板操作指南](docs/PANEL.md) · [操作和设计参考](docs/UI.md) · [部署](docs/DEPLOY.md) · [客户端接入](docs/COMPATIBILITY.md) · [备份恢复](docs/BACKUP.md) · [验证结果](docs/VALIDATION.md)

## 在本机试用完整面板

下载[适合本机的发行包](https://github.com/mini3535/nodehub/releases/latest)并解压，在有 `nodehub` 文件的目录运行。

```sh
./nodehub -demo
```

打开 [本机订阅转换页](http://127.0.0.1:8787/#convert)，点「试用示例」。Apple 芯片的 Mac 也可以双击解压目录中的 `start-demo.command` 启动。演示只允许本机访问，含 28 个虚构节点、3 个分组、1 条示例链路、2 份已发布订阅。可以编辑、签发、撤销和回退，重启即重置。示例地址不能用于联网。演示自动以管理员身份进入，请勿录入真实凭据。独立用户登录需使用正式实例。

## 把节点转成订阅

1. 粘贴节点链接，每行一个，或拖入 Base64、Mihomo YAML 或 sing-box JSON 文件。自托管版还可从节点列表直接点「转换」，或粘贴 HTTPS 订阅地址并点「读取并预览」。
2. 选择客户端与模板。Clash Verge Rev 和 OpenClash 可使用「手动选择」。路由器已维护本地规则时选「仅节点 Provider」。高级设置可按名称和协议筛选。
3. 浏览器版自动预览，自托管版点「预览配置」。可以放大查看脱敏结果，出错时展开「解析明细」检查原因。对能匹配原文的错误行，点「定位输入」直接修改。
4. **临时使用**选「配置文件」复制或下载，节点库保持不变。**持续订阅**时，面板地址可供设备访问就能直接使用。若另设下载域名，请在系统设置填写设备能访问的 HTTPS 根地址。切换到「订阅链接」，核对名称、设备和有效期，点「生成订阅链接」。生成时会保存节点、发布新订阅并签发设备授权。链接仅显示一次，请复制到对应客户端。同一订阅可用「添加其他设备」继续发放各自的链接。

从 Shadowrocket 复制的 VLESS 分享链接可直接粘贴。即使 `vless://` 后看不到 `@` 和端口，也无需手动解码。带 `pbk` 和 `xtls=2` 的链接会保留 REALITY 与 Vision 设置。[查看支持的参数](docs/COMPATIBILITY.md#vless-分享链接)

上游订阅按点击读取时的内容生成快照，不保存上游地址，不作定时同步。后续修改本地节点并重新发布，设备刷新原链接就能获得新版本。请把下载文件、剪贴板内容和订阅链接视作密码。详见[格式和使用场景](docs/COMPATIBILITY.md)。

## 用分组维护多台设备

1. 在「节点管理」手动录入已有节点，或用「批量导入」粘贴链接、选择 YAML，检查错误与重复项后确认。可使用 [示例数据](examples/nodes.yaml) 演练。
2. 在「节点管理 → 节点组」选择要给路由器使用的节点。节点组决定发哪些节点，分流策略决定客户端如何选节点。
3. 新建电脑订阅，选「全部已启用节点」与「完整配置」。路由器若已有规则，另建一份「指定节点组」与「仅节点 Provider」订阅。
4. 在「订阅管理」预览并发布。多选同时发布时，任意一份不通过都会保留原有线上版本。
5. 为每台设备签发独立链接并立即复制。完整配置可直接订阅，Provider 需要在现有配置中引用，详见[示例](docs/COMPATIBILITY.md)。

日常修改先保存为草稿。重新发布后，设备下一次刷新原链接就能获得更新。每份保留最近 10 个发布版本。**撤销只能阻止后续下载**，凭据泄露时还需在节点服务端更换凭据。

## 当前范围

| 功能 | v0.1.15 |
| --- | --- |
| 转换 | Mihomo 完整配置、仅节点 Provider、sing-box JSON、逐行分享链接和通用 Base64 |
| 节点库 | VLESS、VMess、Trojan、AnyTLS、Shadowsocks、SOCKS5、Hysteria2、TUIC 的常用参数。支持卡片、列表、拖动排序、标签、分组、批量管理和本地字段检查 |
| 策略与发布 | 手动选择、自动选择、故障转移、简易分流规则、脱敏预览、差异、快照回退 |
| 链式代理 | 多链路复用节点、顺序调整、脱敏预览、完整配置下载和发布 |
| 用户与访问 | 管理员和订阅用户分权、独立用户页、设备数量限制、授权到期、重发和撤销 |
| 数据 | 操作记录、加密存储、一致性备份和离线恢复 |
| 服务器与探针 | 登记资产、关联节点、可选 Linux 资源监测。自动部署节点服务留待后续版本 |

面板只管理和转换配置，不转发代理流量。只有在转换页确认读取时，面板才会访问指定的公网 HTTPS 订阅。可选探针仅向配置的面板上报主机指标。启用自动 HTTPS 后，证书管理会联系签发机构及所选 DNS 服务商，通知功能只在配置后启用。不会执行导入文件里的远程引用。运行时无需安装 Node.js、Mihomo 或独立数据库。节点体检只检查本地配置。客户端的自动选择和故障转移会按策略自行检查网络。

## 从源码构建

用 Go 1.27、Node.js 24 和 npm，在项目根目录执行。先构建前端，再将静态资源嵌入 Go 程序。

```sh
(cd web && npm ci && npm run build)
go test ./...
go build -trimpath -ldflags='-s -w' -o bin/nodehub .
./bin/nodehub -demo
```

运行 `./scripts/release.sh` 生成 Linux AMD64、Linux ARM64、macOS ARM64、源码包和 SHA-256 清单。详见[贡献指南](CONTRIBUTING.md)。

[安全说明](SECURITY.md) · [版本记录](CHANGELOG.md) · [Apache-2.0](LICENSE) · [第三方声明](THIRD_PARTY_NOTICES.txt)

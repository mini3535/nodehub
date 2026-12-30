# NodeHub

把自建节点转换为 Clash Verge Rev、OpenClash 等客户端可用的配置，或为每台设备生成能单独撤销的订阅链接。自托管版还能监控 Linux 主机、编排多跳链路，给家人或团队成员分配各自的订阅。

**v0.1.10** · 中文界面 · 单管理员与独立订阅用户 · Go 单进程 · SQLite · Apache-2.0

[在线转换](https://mini3535.github.io/nodehub/) · [Docker 离线安装包](https://github.com/mini3535/nodehub/releases/download/v0.1.10/nodehub-v0.1.10-docker.zip) · [全部下载](https://github.com/mini3535/nodehub/releases/latest) · [部署指南](docs/DEPLOY.md)

| 想要做什么 | 选择 |
| --- | --- |
| 把自建节点转成 Clash YAML、sing-box JSON 或通用分享链接 | [打开浏览器版](https://mini3535.github.io/nodehub/)，直接粘贴节点或拖入文件。转换在浏览器内完成，加载后可断网使用，输入内容不上传 |
| 保存节点、读取 HTTPS 订阅、签发设备链接或定期更新客户端配置 | 在自己的服务器上运行[完整面板](docs/PANEL.md)。每台设备可单独撤销授权 |
| 多跳链路、探针监控、用户自助领取订阅 | 登录自托管面板，使用「链式代理」「探针中心」「用户与访问」 |

## 快速开始

在 **Linux 服务器** 的网页终端或 SSH 运行一次。新装、升级和换端口都用这一条命令。需要 Docker Engine 28+、支持 `up --wait` 的 Compose 插件、curl 和 sha256sum。

```sh
curl -fsSL --retry 3 https://github.com/mini3535/nodehub/releases/latest/download/install-online.sh -o ~/nodehub.sh && sh ~/nodehub.sh
```

**80、443 已被占用**时，可以选 **3**，输入服务器 IPv4 和空闲端口，例如 `8969`。先在云安全组把该端口的 TCP 入站来源限制为自己的 IP，再输入 `yes`。在可信网络用浏览器打开菜单给出的 `http://服务器IP:8969/`。端口冲突可以当场重选，其他网站继续运行。

| 选择 | 适用情况 | 浏览器地址示例 |
| --- | --- | --- |
| 1 · 使用已有 HTTPS 反代 | 已有域名和证书，反代监听 8443，上游设为 `http://127.0.0.1:8969`。两个端口可分别指定 | `https://panel.example.org:8443/` |
| 2 · 免自有域名 HTTPS | 用自己的 [Tailscale](https://tailscale.com/download/linux) 账号授权 Funnel。公网端口可选 443、8443、10000，登录页公开 | `https://设备名.网络名.ts.net:8443/` |
| 3 · IP + 自选端口 | 限可信网络，HTTP 明文传输。公网长期使用建议选 HTTPS | `http://192.0.2.10:8969/` |

**已有 NodeHub** 可选 `0` 保留入口原地升级，或直接选 `1`、`2`、`3` 更换入口。标准部署沿用原数据卷、账号、节点和设备授权。首次设置在菜单选 `k` 查看一次性密钥，已有管理员用 `admin` 和原密码登录。升级前请[备份数据库和主密钥](docs/BACKUP.md)。

**下次打开** 直接用浏览器收藏的管理网址，关掉终端后服务继续运行。在服务器输入 `sh ~/nodehub.sh` 可重新打开菜单。选 `s` 查看网址和状态，选 `n` 添加快捷命令 `nh`，若已占用则尝试 `nhub`。菜单还可以看日志、启动、停止或重启。

[端口和反代配置](docs/DEPLOY.md#选择端口与核对网址) · [免域名 HTTPS](docs/DEPLOY.md#选择-tailscale-funnel) · [原地升级](docs/DEPLOY.md#升级现有部署) · [离线部署](docs/DEPLOY.md#docker-离线安装包)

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
4. **临时使用**选「配置文件」复制或下载，节点库保持不变。**持续订阅**请先在系统设置填写设备能访问的 HTTPS 根地址，切换到「订阅链接」，核对名称、设备和有效期，点「生成订阅链接」。生成时会保存节点、发布新订阅并签发设备授权。链接仅显示一次，请复制到对应客户端。同一订阅可用「添加其他设备」继续发放各自的链接。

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

| 功能 | v0.1.10 |
| --- | --- |
| 转换 | Mihomo 完整配置、仅节点 Provider、sing-box JSON、逐行分享链接和通用 Base64 |
| 节点库 | VLESS、VMess、Trojan、AnyTLS、Shadowsocks、SOCKS5、Hysteria2、TUIC 的常用参数。支持卡片、列表、拖动排序、标签、分组、批量管理和本地字段检查 |
| 策略与发布 | 手动选择、自动选择、故障转移、简易分流规则、脱敏预览、差异、快照回退 |
| 链式代理 | 多链路复用节点、顺序调整、脱敏预览、完整配置下载和发布 |
| 用户与访问 | 管理员和订阅用户分权、独立用户页、设备数量限制、授权到期、重发和撤销 |
| 数据 | 操作记录、加密存储、一致性备份和离线恢复 |
| 服务器与探针 | 登记资产、关联节点、可选 Linux 资源监测。自动部署节点服务留待后续版本 |

面板只管理和转换配置，不转发代理流量。只有在转换页确认读取时，面板才会访问指定的公网 HTTPS 订阅。可选探针仅向配置的面板上报主机指标。不会执行导入文件里的远程引用。运行时无需安装 Node.js、Mihomo 或独立数据库。节点体检只检查本地配置。客户端的自动选择和故障转移会按策略自行检查网络。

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

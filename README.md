# NodeHub

把自建节点转换为 Clash Verge Rev、OpenClash 等客户端可用的配置，或为每台设备生成能单独撤销的订阅链接。一个轻量服务同时管理节点库、转换、发布和备份。

**v0.1.4** · 中文界面 · 单管理员 · Go 单进程 · SQLite · Apache-2.0

[在线转换](https://mini3535.github.io/nodehub/) · [Docker 离线安装包](https://github.com/mini3535/nodehub/releases/download/v0.1.4/nodehub-v0.1.4-docker.zip) · [全部下载](https://github.com/mini3535/nodehub/releases/latest) · [部署指南](docs/DEPLOY.md)

| 想要做什么 | 选择 |
| --- | --- |
| 把自建节点转成 Clash YAML、sing-box JSON 或通用分享链接 | [打开浏览器版](https://mini3535.github.io/nodehub/)，直接粘贴节点或拖入文件。转换在浏览器内完成，加载后可断网使用，输入内容不上传 |
| 保存节点、读取 HTTPS 订阅、签发设备链接或定期更新客户端配置 | 在自己的服务器上运行完整面板。每台设备可单独撤销授权 |

## 快速开始

在 **Linux 服务器的网页终端或 SSH** 里运行下面这一行。需要 Docker Engine 28+、支持 `up --wait` 的 Compose 插件、curl 和 sha256sum。新装、换端口和原地升级都用同一条命令。

```sh
curl -fsSL --retry 3 https://github.com/mini3535/nodehub/releases/latest/download/install-online.sh -o ~/nodehub.sh && sh ~/nodehub.sh
```

**80 和 443 都在用？** 如果在可信网络直接用 IP，先把云安全组的 TCP 8969 入站来源限制为自己的 IP。选 **3**，填服务器 IPv4，输入 `8969` 或其他空闲端口，确认后在浏览器打开向导显示的 `http://服务器IP:8969/`。端口被占用可以当场重选。公网管理建议使用下面的 HTTPS 入口。

| 选择 | 浏览器地址示例 | 需要准备 |
| --- | --- | --- |
| 1 · 已有 HTTPS 反代 | `https://panel.example.org:8443/` | 域名、证书和已监听 8443 的反代。上游填 `http://127.0.0.1:8969`，两个端口可分别选择 |
| 2 · 免自有域名 HTTPS | `https://设备名.网络名.ts.net:8443/` | 服务器安装并登录 [Tailscale](https://tailscale.com/download/linux)，准备 jq 和 GNU timeout，确认允许 Funnel 公开登录页。公网端口可选 443、8443 或 10000 |
| 3 · IP + 自选端口 | `http://192.0.2.10:8969/` | 换成你的服务器 IPv4。明文 HTTP 只适合已限制来源的可信网络 |
| 4 · 仅服务器本机 | `http://127.0.0.1:8787/` | 新装默认选项，只有服务器本机或 SSH 隧道能用 |
| 0 · 原地升级 | 保留原入口 | 仅已有标准部署可选，保留原数据卷、登录密码、节点和设备授权 |

**下次怎么打开？** 在浏览器收藏管理地址。服务器运行 `sh ~/nodehub.sh` 随时打开菜单。选 `s` 核对网址与状态，选 `k` 查看首次设置用的一次性密钥，选 `n` 可添加快捷命令 `nh`，已占用时尝试 `nhub`。菜单还可以看日志、启动、停止或重启。首次登录用密钥设置管理员密码，已有管理员直接用原密码。关掉终端后服务继续运行。

向导会核对本机端口、首页和 HTTPS 入口。若只看到“待核对地址”，请先检查 DNS、证书和反代，切勿在占位页输入密码。向导保留原有网站，不修改 DNS、防火墙或已有反代。

详见[端口和反代配置](docs/DEPLOY.md#联网安装向导)与[原地升级说明](docs/DEPLOY.md#升级现有部署)。

## 用服务器 Docker 面板部署

完整面板运行在你自己的服务器上。部署完成后，用浏览器打开服务器 IP 或绑定的域名，日常管理无需保持电脑终端运行。

在服务器的项目目录放入[在线 Compose 文件](https://github.com/mini3535/nodehub/releases/download/v0.1.4/compose.ghcr.yaml)，保存为 `compose.yaml`。按需要配置访问方式，然后使用服务器的 Docker 面板部署，或运行下方命令。

| 访问方式 | 在服务器上设置 | 浏览器入口 |
| --- | --- | --- |
| **HTTPS 域名，推荐** | 保持默认本机绑定。在 `.env` 设置 `COOKIE_SECURE=true`，将域名的 HTTPS 反代指向 `127.0.0.1:8787`。也可使用 [Caddy 示例](deploy/Caddyfile.panel) | `https://你的域名/` |
| **IP 直连，限可信网络** | 在 `.env` 设置 `NODEHUB_BIND=0.0.0.0`，将端口 8787 的入站来源限制为自己的 IP 或私网 | `http://服务器IP:8787/` |

```sh
docker compose up -d --wait
docker compose exec nodehub /nodehub -show-setup-key
```

首次登录需要一次性初始化密钥和自设密码。直接使用 IP 时是明文 HTTP，正式使用建议选 HTTPS。默认仅开放服务器本机端口。端口冲突可用 `NODEHUB_PORT` 修改，访问地址和反代上游也随之调整。

也可使用[双架构 Docker 离线包](https://github.com/mini3535/nodehub/releases/download/v0.1.4/nodehub-v0.1.4-docker.zip)。已有实例请见[原目录升级](docs/DEPLOY.md#升级现有部署)。更多配置见[部署指南](docs/DEPLOY.md)。

## 自托管界面

![订阅转换](docs/images/convert.png)

[手机转换页](docs/images/convert-mobile.png) · [节点管理](docs/images/nodes.png) · [手机布局](docs/images/mobile.png) · [深色主题](docs/images/dark.png) · [部署](docs/DEPLOY.md) · [客户端接入](docs/COMPATIBILITY.md) · [备份恢复](docs/BACKUP.md) · [验证结果](docs/VALIDATION.md)

## 在本机试用完整面板

下载[适合本机的发行包](https://github.com/mini3535/nodehub/releases/latest)并解压，在有 `nodehub` 文件的目录运行。

```sh
./nodehub -demo
```

打开 [本机订阅转换页](http://127.0.0.1:8787/#convert)，点「试用示例」。Apple 芯片的 Mac 也可以双击解压目录中的 `start-demo.command` 启动。演示只允许本机访问，含 28 个虚构节点、3 个分组、2 份已发布订阅。可以编辑、签发、撤销和回退，重启即重置。示例地址不能用于联网。演示无需密码，请勿录入真实凭据。

## 把节点转成订阅

1. 在「订阅转换」粘贴节点或 HTTPS 订阅地址，每行一个。也可选择节点库、拖入文件，或粘贴 Base64、Mihomo YAML、sing-box JSON。远程来源需点击「读取并预览」。
2. 选择客户端与模板。Clash Verge Rev 和 OpenClash 可使用「手动选择」。路由器已维护本地规则时选「仅节点 Provider」。高级设置可按名称和协议筛选。
3. **临时使用**可预览、下载或复制配置，节点库保持不变。**持续订阅**请先在系统设置填写设备能访问的 HTTPS 根地址，再点「生成订阅链接」。复制这次显示的链接，添加到客户端。生成时会保存选中的节点、发布独立订阅并签发设备授权。

上游订阅按点击读取时的内容生成快照，不保存上游地址，不作定时同步。后续修改本地节点并重新发布，设备刷新原链接就能获得新版本。请把下载文件、剪贴板内容和订阅链接视作密码。详见[格式和使用场景](docs/COMPATIBILITY.md)。

## 正式使用

**二进制**在本机直接运行下列命令。首次访问时设置至少 12 个字符的管理员密码。正式库初始为空，无默认密码。固定好数据目录，保留其中的 `master.key`。

```sh
./nodehub -addr 127.0.0.1:8787 -data ./data
```

**Linux VPS** 可以在解压后的 Linux 发行包目录直接用 Compose。包内 Dockerfile 只复制预编译程序和许可文件，可离线构建。源码目录的 Dockerfile 则会从头编译前后端。

```sh
docker compose up -d --build
docker compose exec nodehub /nodehub -show-setup-key
```

默认只在服务器本机开放。可按[部署指南](docs/DEPLOY.md)配置 HTTPS 域名、可信网络 IP 直连，或继续使用 SSH 隧道。

## 用分组维护多台设备

1. 在「节点管理」手动录入已有节点，或用「批量导入」粘贴链接、选择 YAML，检查错误与重复项后确认。可使用 [示例数据](examples/nodes.yaml) 演练。
2. 在「节点组」选择要给路由器使用的节点。节点组决定发哪些节点，分流策略决定客户端如何选节点。
3. 新建电脑订阅，选「全部已启用节点」与「完整配置」。路由器若已有规则，另建一份「指定节点组」与「仅节点 Provider」订阅。
4. 在「订阅管理」预览并发布。多选同时发布时，任意一份不通过都会保留原有线上版本。
5. 为每台设备签发独立链接并立即复制。完整配置可直接订阅，Provider 需要在现有配置中引用，详见[示例](docs/COMPATIBILITY.md)。

日常修改先保存为草稿。重新发布后，设备下一次刷新原链接就能获得更新。每份保留最近 10 个发布版本。**撤销只能阻止后续下载**，凭据泄露时还需在节点服务端更换凭据。

## 当前范围

| 功能 | v0.1.4 |
| --- | --- |
| 转换 | Mihomo 完整配置、仅节点 Provider、sing-box JSON、逐行分享链接和通用 Base64 |
| 节点库 | VLESS、VMess、Trojan、AnyTLS、Shadowsocks、SOCKS5、Hysteria2、TUIC 的常用参数。支持卡片、列表、拖动排序、标签、分组、批量管理和本地字段检查 |
| 策略与发布 | 手动选择、自动选择、故障转移、简易分流规则、脱敏预览、差异、快照回退 |
| 访问与数据 | 设备授权、到期、重发、撤销、操作记录、加密存储、一致性备份和离线恢复 |
| 服务器 | 登记资产和关联节点。v0.2 计划接入受管主机的自动部署、更新与回退 |

面板只管理和转换配置，不转发代理流量。只有在转换页确认读取时，服务器才会访问指定的公网 HTTPS 订阅。不会执行导入文件里的远程引用。运行时无需安装 Node.js、Mihomo 或独立数据库。节点体检只检查本地配置。客户端的自动选择和故障转移会按策略自行检查网络。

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

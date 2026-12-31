# 部署与访问

NodeHub 完整版部署在你自己的 Linux 服务器上。安装完成后，用电脑或手机浏览器打开显示的网址。关闭服务器终端后，服务继续运行。GitHub Pages 提供浏览器内转换，账号、节点保存和设备订阅由自托管完整版提供。v0.1.14 起可在[在线转换](https://mini3535.github.io/nodehub/#subscribe)填写自己的 HTTPS 管理网址，在面板接收节点并生成链接。无需配置跨域 API。

## 快速开始

在 **Linux 服务器** 的网页终端或 SSH 登录后执行。需要 Docker Engine 28+、Docker Compose v2 插件、curl 和 sha256sum，支持 AMD64 与 ARM64。安装器不会替换 Docker、修改防火墙或停止其他网站。

```sh
curl -fsSL --retry 3 https://raw.githubusercontent.com/mini3535/nodehub/main/install.sh -o ~/nodehub-install.sh
sh ~/nodehub-install.sh
```

入口脚本查询最新正式版，下载对应管理器并核对 SHA-256。下载或校验失败时，已有服务保持原样。默认项目目录为 `~/nodehub`，也可将绝对路径作为第一个参数。已有标准实例会被识别并进入原目录，无需重新安装。

### 部署选项

| 选择 | 最终浏览器地址示例 | 准备条件 |
| --- | --- | --- |
| 1 · IP 或域名加 HTTP 端口 | `http://192.168.1.10:8969/` | 无需证书，端口可改。仅供限制来源的可信网络 |
| 2 · 已有 HTTPS 反代 | `https://panel.example.org:8443/` | 在现有宝塔、1Panel、Nginx 或 Caddy 中准备 HTTPS 站点和反代 |
| 3 · 独立 HTTPS 端口 | `https://panel.example.org:18443/` | 自动申请并续期，或提供已有证书与私钥。可自选端口 |
| 4 · 免自有域名 HTTPS | `https://设备名.网络名.ts.net:8443/` | 自己的 Tailscale 账号，完成设备登录和 Funnel 授权 |

**80、443 都被占用时**，能配置现有 HTTPS 站点就选 2，继续使用该站点的端口和证书，NodeHub 无需 DNS 令牌。想单独开端口，选 3 导入已有证书，或用 DNS 验证自动申请。向导会检查常见反代、监听端口和 Docker 已发布端口，保留原有服务。检测到反代软件不代表站点已经配置完成。

**下次怎么打开**，直接使用浏览器收藏的网址。服务器上输入 `nh` 可查看网址和管理菜单，无需记住安装目录。名称被占用时尝试 `nhub`，都不可用时显示完整脚本命令。退出菜单和关闭 SSH 不会停止服务。

## 部署结构

```text
浏览器 / 客户端
  ├─ 1 HTTP → 自选宿主机端口 → NodeHub HTTP
  ├─ 2 HTTPS → 已有反向代理 → NodeHub HTTP
  ├─ 3 HTTPS → 自选宿主机端口 → NodeHub 原生 TLS
  └─ 4 HTTPS → Tailscale Funnel → NodeHub HTTP
                                      │
                             单个 Go 进程 + 内嵌网页
                                      │
                          原命名卷 nodehub_nodehub-data
                           SQLite / 主密钥 / 初始化密钥 / HTTPS 状态
```

每次只启用一种入口。容器内部端口为 `8787`。选择 3 时，该内部端口提供 HTTPS，其余方式提供 HTTP。选择 2 和 4 时，宿主机发布到 `127.0.0.1`。选择 1 时，默认仅限本机，可改为指定网卡或全部 IPv4 网卡。选择 3 时，面板发布到 `0.0.0.0`，仅 HTTP 验证或独立 TLS 验证会增加验证端口。请按实际网络设置入站规则。

安装目录保存部署配置和管理器，默认结构如下。

```text
~/nodehub/
  compose.yaml                # 固定发行版镜像与原数据卷
  .env                        # 入口、监听端口与证书位置
  .nodehub-manager.sh         # 持久管理器，供 nh 调用
  .nodehub-backup.*/          # 每次变更前的配置备份
  .nodehub-last-entry         # 上次入口的备份位置和校验值
  .nodehub-tls.*/             # 自备证书或 DNS 凭据的受限副本
  tls/                       # 未启用原生 TLS 时的空挂载目录
```

数据库在 Docker 命名卷中，与安装目录分开。运行时不需要 Node.js 或独立数据库服务。服务容器使用 UID/GID `10001:10001`、只读根文件系统和受限能力，证书目录只读挂载。不会为数据库开放公网端口。

## 选择端口与核对网址

### 选择 1 用 IP 或域名加 HTTP 端口

1. 选 1，按回车只允许本机访问。输入 `lan` 再填网卡 IPv4，可只绑定指定网卡。输入 IPv4、域名或完整的 `http://地址:端口/` 会监听全部 IPv4 网卡。使用域名时先配置 DNS。
2. 选择空闲端口，例如 `8969`。默认候选为 `8787`，被占用时改用其他端口。
3. 本机以外的入口需阅读 HTTP 明文提醒，确认已将入站来源限制到可信网络，再输入 `yes`。
4. 等待镜像就绪、本机健康检查和首页检查完成，打开安装器给出的 **http://** 网址。
5. 云安全组、防火墙和 NAT 如需配置，只放行所选 TCP 端口及必要来源。不需要放行数据库或其他管理端口。

HTTP 会以明文传输密码、节点和订阅，仅适用于可信网络。公网长期使用建议选择 HTTPS 入口。宿主机本机检查成功，仍需从实际访问设备核对入站可达性。

非交互示例仅用于已限制来源的可信网络。

```sh
sh ~/nodehub-install.sh --direct http://192.0.2.10:8969/ --bind 192.0.2.10 --confirm-ip
```

### 选择 2 对接已有 HTTPS 反代

1. 在原有反代中准备域名、有效证书和 HTTPS 监听端口，例如 `8443`。NodeHub 不会创建该站点或自动申请证书。
2. 在安装菜单选择 2，填写 `https://panel.example.org:8443/`。网址只支持根路径，不能附带登录路径、密码或查询参数。
3. 设置 NodeHub 本机上游端口，例如 `8787`。它与浏览器 HTTPS 端口分别配置，不能混用。
4. 同机宿主机反代指向 `http://127.0.0.1:8787`，转发全部路径，保留原始 Host 及其端口。
5. 等待安装器核对 HTTPS 证书、版本、实例标记与首页，再从外部网络打开网址。

安装后运行 `nh --proxy` 或选 `p`，查看按实际域名和端口生成的 Nginx、Caddy 和宝塔配置。向导不会修改现有站点。保存并重载站点配置后，用 `nh --diagnose` 检查。

Nginx 站点中可使用以下上游片段，证书和 `listen` 由已有站点配置管理。

```nginx
location / {
    proxy_pass http://127.0.0.1:8787;
    proxy_set_header Host $http_host;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
}
```

完整 Caddy 示例见 [Caddyfile.panel](../deploy/Caddyfile.panel)。按实际域名、浏览器端口和上游端口修改。设置界面中的公开订阅根地址也应包含实际 HTTPS 端口。

#### 反向代理也在 Docker 容器内

容器内的 `127.0.0.1` 指向该容器自身。反代容器与 NodeHub 共用 `nodehub_default` 网络时，上游使用 `http://nodehub:8787`。

```sh
# 替换为你实际使用的反代容器名
docker network connect nodehub_default REVERSE_PROXY_CONTAINER
```

建议在反代自身的 Compose 中将 `nodehub_default` 声明为 external 网络，保留其原网络，避免重建后丢失连接。此 HTTP 上游适用于选择 2 的配置。选择 3 后，NodeHub 内部端口也会切为 HTTPS。

若只有域名而没有 HTTPS 站点，改用选择 1、3 或 4。填写一个 https 网址不会自动建立证书与转发。

### 选择 3 使用独立 HTTPS 端口

填写域名或完整网址，再选择证书来源。浏览器端口和签发证书所用的端口可以不同。首次自动申请时优先提供 443，已占用则建议其他空闲端口。已在网址里填入端口时，向导优先使用该值。

**改用已有 HTTPS 站点**时，在证书来源、验证方式或 DNS 服务商菜单输入 `p`，保留已填域名。核对站点的 HTTPS 端口和 NodeHub 本机上游端口，再按[反代配置](#选择-2-对接已有-https-反代)设置站点。向导不会修改原有网站。管理菜单中的 `p` 用于查看配置示例。

#### 有域名，自动申请和续期

1. 将域名解析到这台服务器，确认 DNS 中每个对外地址都能连到正确的主机。向导使用 IPv4 发布端口。仅有 IPv4 入口时不要留下失效的 AAAA 记录。
2. 选 `3 → 1`，按下面的条件选择验证方式。填写联系邮箱并阅读 Let's Encrypt 订户协议，输入 `yes` 后才会申请公开证书。
3. 开放面板的 TCP 端口，并长期保留验证所需的网络条件。首次申请可能需要几分钟。看到 HTTPS 验证通过后，在浏览器收藏完整网址。

| 验证方式 | 公网入站要求 | 用途 |
| --- | --- | --- |
| 1 · HTTP-01 | TCP 80 直达本机，映射至容器 9080 | 80 空闲。该端口只用于验证，面板走 HTTPS |
| 2 · TLS-ALPN-01 | TCP 443 直达本机 | 80 被占用。面板使用 443 时共用监听，选其他端口时额外映射 443 至容器 9443 |
| 3 · DNS-01 | 验证不需要 80 或 443 | 已有网站或非标准端口，使用 DNS API 临时添加和清理 TXT 记录 |

HTTP 和 TLS 验证均不需要 DNS 令牌。**80 和 443 都有其他服务时**，如果没有现成 HTTPS 站点和证书，可选 `3 → 1 → 3`。此时只需按实际使用范围放行所选的面板端口。验证仍需要出站网络、DNS 解析、正确的服务器时间与可用的 DNS 授权。

#### Cloudflare 浏览器授权

DNS 服务商菜单默认的 Cloudflare 选项已经支持浏览器授权。先用 nh --update 升级到 v0.1.16，再进入 nh → c → 3，选择自动证书、DNS 验证和 1 · Cloudflare 浏览器授权。

1. 填写域名和证书联系邮箱，确认协议与网站端口。程序自动下载包含固定版本 Cloudflare 官方 CLI 的可选镜像，原服务继续运行。
2. 打开终端显示的「验证码已填入」链接。浏览器上核对设备代码，登录管理该域名的 Cloudflare 账号并确认权限。无需创建 API 令牌或回到终端粘贴凭据。
3. 程序自动接收授权，检查账号能否读取目标区域，限制保存目录权限，再申请证书并切换服务。后续续期、重启和升级自动复用并刷新授权。拒绝、超时或验证失败时保留原服务与配置。

程序仍只运行一个 NodeHub 容器。普通镜像保持 Go 单程序，只有浏览器授权使用额外包含 Node.js 与官方 cf 1.4.0 的镜像。授权流程无需在服务器额外监听回调端口，不需要在自己的电脑运行本地终端。详情见[浏览器授权镜像说明](../cloudflare/README.md)及 [Cloudflare 官方登录文档](https://developers.cloudflare.com/api/tooling/auth/login/)。

**请核对授权范围。** 仅请求区域读取、DNS 编辑与离线刷新。OAuth 权限可能覆盖账号内的多个区域，以 Cloudflare 确认页为准。NodeHub 的调用限制为所选域名的 ACME TXT 创建与精确清理。希望云端权限严格限制到单个区域时，在服务商菜单选 t，使用手动令牌。f 可读取现有凭据文件。

手动令牌方式打开[官方权限模板](https://dash.cloudflare.com/?to=/:account/api-tokens&permissionGroupKeys=%5B%7B%22key%22%3A%22zone%22%2C%22type%22%3A%22read%22%7D%2C%7B%22key%22%3A%22dns%22%2C%22type%22%3A%22edit%22%7D%5D&name=NodeHub%20DNS)，只选择面板域名所在的区域，确认区域读取与 DNS 编辑。在最后的隐藏输入处粘贴令牌值。已有授权在同域名重配时选 r 沿用，更换账号或凭据可用 nh → e → 6 重新配置。

**浏览器端口取决于是否启用代理。** 开启橙云时，[Cloudflare 默认支持的 HTTPS 端口](https://developers.cloudflare.com/fundamentals/reference/network-ports/)为 `443`、`8443`、`2053`、`2083`、`2087`、`2096`。新装向导依次推荐其中的空闲端口。若都是忙碌状态，可改用已有 HTTPS 站点。灰云仅做 DNS 解析，终端用户直接访问服务器，可使用 `15846` 等自选端口。向导不会切换代理状态。DNS 验证成功只能说明域名验证通过，仍需确认网站可达。

#### DNS 凭据文件与其他服务商

其他 DNS 服务商在凭据文件路径处按回车。确认邮箱、协议和端口后，等到出现「不回显」提示，再逐项输入密钥值。也可以填写已有文件的路径，文件权限请设为 600 或 400，每行一个字段，不带引号。只授予目标区域的必要权限。不要使用全局 API 密钥，也不要把凭据放进命令参数、聊天、仓库或普通日志。

| 服务商 | `--acme` 值 | 文件内容 |
| --- | --- | --- |
| Cloudflare 浏览器授权 | `cloudflare-device` | 无需文件，由官方设备授权自动保存与刷新 |
| Cloudflare | `cloudflare` | 一行 `API_TOKEN=你的令牌`，区域读取与 DNS 编辑权限 |
| 阿里云 DNS | `alidns` | 两行 `ACCESS_KEY_ID=AccessKeyId` 和 `ACCESS_KEY_SECRET=AccessKeySecret` |
| 腾讯云 DNSPod | `tencentcloud` | 两行 `ACCESS_KEY_ID=SecretId` 和 `ACCESS_KEY_SECRET=SecretKey` |
| 华为云 DNS | `huaweicloud` | 两行 `ACCESS_KEY_ID=AK` 和 `ACCESS_KEY_SECRET=SK` |

已阅读并同意[订户协议](https://letsencrypt.org/repository/)后，也可在服务器用命令配置。以下是独立示例，选择其中一种。已有部署只改入口时，用 `nh --reconfigure` 替换开头的 `sh ~/nodehub-install.sh`。

```sh
sh ~/nodehub-install.sh --tls panel.example.org --acme http \
  --email admin@example.org --accept-terms

sh ~/nodehub-install.sh --tls panel.example.org:443 --acme tls \
  --email admin@example.org --accept-terms

sh ~/nodehub-install.sh --tls panel.example.org:8443 --acme cloudflare-device \
  --email admin@example.org --accept-terms

sh ~/nodehub-install.sh --tls panel.example.org:18443 --acme cloudflare \
  --email admin@example.org --accept-terms --dns-file /etc/nodehub/dns.env
```

安装器将 DNS 凭据保存到项目下单独的受限目录，先用服务账号检查读取权限。手动凭据只读挂载，浏览器授权目录可写，以保存刷新的凭据。原路径后续修改不会同步到副本。更换 DNS 授权可用 `nh → e → 6`，再次选择验证方式并输入新凭据。首次签发、续期和检查由 NodeHub 进程负责，重启后自动恢复，不需要额外的证书容器或定时任务。

首次安装如果等待签发超时，运行中的服务会继续重试。用 `nh --cert logs` 查看原因，修正网络条件后用 `nh --cert check` 复查。需要更换验证方式可选 `e → 6`。已有部署改入口时，启动或本机检查失败会尝试还原原配置。

#### 已有证书和私钥

选择 `3 → 2`。使用完整 PEM 证书链与对应的无密码私钥。访问地址可以是域名，也可以是证书 SAN 中明确列出的 IPv4。向导会在常见的 Let's Encrypt、宝塔和项目证书目录中查找候选文件，由你确认路径。

安装器先用隔离容器检查名称、用途、有效期与私钥匹配，再为 UID/GID `10001:10001` 创建权限受限的副本。目录权限为 `0700`，文件权限为 `0400`。浏览器和安装器仍要能验证证书链。项目路径不能包含逗号。

```sh
sh ~/nodehub-install.sh --tls https://panel.example.org:18443/ \
  --tls-cert /etc/letsencrypt/live/panel.example.org/fullchain.pem \
  --tls-key /etc/letsencrypt/live/panel.example.org/privkey.pem

# 让安装器从原路径重新导入一对文件，原目录保留供回退
nh --reconfigure \
  --tls-cert /etc/letsencrypt/live/panel.example.org/fullchain.pem \
  --tls-key /etc/letsencrypt/live/panel.example.org/privkey.pem

# 沿用域名、证书与验证方式，仅修改访问端口
nh --reconfigure --port 19443
```

**自备证书由原签发工具续期**。NodeHub 每 30 秒检查容器当前挂载目录里的 `cert.pem`、`key.pem`。需要无重启换证时，可在原工具的续期钩子里更新这两个文件，保持原文件权限及所有者，用同目录临时文件和重命名替换。只更新挂载目录外的原文件不会改变副本。手动重新导入会在新目录验证后重建容器。

#### 管理证书与告警

运行 `nh`，选 `e` 查看签发机构、到期时间、剩余天数、上次检查和自动续期状态。仅独立 HTTPS 使用此菜单，选择 2 和 4 时证书由对应服务管理。

| 命令 | 作用 |
| --- | --- |
| `nh --cert status` | 查看状态和过期提醒 |
| `nh --cert check` | 立即检查续期窗口，或重读自备证书。未到续期时间不会重复签发 |
| `nh --cert force` | 主动申请新证书，会占用 CA 额度，慎用 |
| `nh --cert pause` / `nh --cert resume` | 暂停或恢复自动续期，暂停状态在重启后保留 |
| `nh --cert logs` | 从容器最近 300 行日志中筛选证书事件 |
| `nh --cert webhook` | 交互输入 HTTPS 通知网址，输入 `off` 关闭。也可从受限文件重定向标准输入 |

自动模式启动时检查证书，随后每小时检查一次，并使用 CA 的 ARI 续期建议与有效期窗口。证书更新后校验名称、密钥、信任链和有效期，通过本机 HTTPS 健康检查后保存。失败时保留原证书并逐步延长重试间隔，最长 6 小时。重试和提醒不会跳过到期时间。没有有效证书时不会提供明文面板。连续失败、没有可用证书和到期前 14 天内会记录提醒。可选通知以 HTTPS POST 发送 `service`、`host`、`message` 三个 JSON 字段，不跟随重定向。通知地址按证书来源和域名分别保存。

从旧版升级时先执行 `nh --update`，升级会沿用原入口。v0.1.12 的自备证书不会自动改成 ACME。需要时再选 `c → 3`。

### 选择 Tailscale Funnel

1. 在服务器安装 Tailscale、jq 和提供 `timeout` 的 GNU coreutils，使用自己的账号执行 `tailscale up` 完成设备登录。
2. 网络需允许 MagicDNS、HTTPS 证书和 Funnel。选择 4，输入公网 HTTPS 端口和 NodeHub 本机端口。公网端口可选 `443`、`8443`、`10000`，本机端口可自选。
3. 阅读公网开放提醒，输入 `yes`。如 Tailscale 提示授权，在其官方页面完成设备及 Funnel 授权。
4. 安装器核对入口未被其他 Serve/Funnel 规则占用后，只设置本次入口。NodeHub 绑定回环并使用 Secure Cookie。
5. 检查通过后打开生成的 `ts.net` 网址。该网址的登录页对公网开放，首次初始化仍需要一次性密钥。

此方式依赖 Tailscale 服务、账号权限、DNS 和网络可达性。安装器不读取账号密码，不要求把账号授权密钥保存进项目。

授权中断时先核对 `tailscale funnel status` 与 NodeHub 的本机端口。以下示例只适用于已确认公开整个面板，且对应路径没有被其他服务使用的情况。

```sh
tailscale serve status
tailscale funnel --bg --https=8443 --set-path=/ http://127.0.0.1:8787
tailscale funnel status
```

更改入口或本机目标端口之前，若旧 Funnel 仍指向原目标，安装器会提示先关闭该项，避免旧端口被其他服务复用后继续公开。只关闭自己核对过的端口和路径，勿执行清空全部配置的命令。

```sh
tailscale funnel --bg --https=8443 --set-path=/ off
```

## 首次设置和日常打开

安装结束会显示浏览器网址。首次安装选 `k` 查看一次性初始化密钥，在网页中输入密钥并设置管理员密码。初始化后使用 `admin` 和自己设置的密码登录，密钥随即失效。安装器不会把密钥正文写入普通安装日志。

若快捷命令不可用，可在原项目目录执行。

```sh
docker compose exec -T nodehub /nodehub -show-setup-key
```

已初始化的实例直接用原密码登录。看不到 setup.key 不代表原数据丢失。不要为重新登录删除数据卷。

### 同一个管理菜单

| 操作 | 功能 |
| --- | --- |
| `nh`，回车或 `s` | 查看本机状态与保存的网址，不重建容器 |
| `d` | 检查服务、HTTPS、DNS 和入口，显示具体故障提示 |
| `c` | 修改访问方式、端口或载入证书，沿用当前应用镜像 |
| `a` | 只修改宿主机端口，独立 HTTPS 保留原证书。反代模式下修改本机上游端口 |
| `e` | 独立 HTTPS 的证书状态、续期、日志和通知 |
| `p` | 按当前域名生成反代配置，仅显示 |
| `v` | 恢复上一次入口，使用当前版本和数据卷。恢复明文直连或 Funnel 仍需确认 |
| `u` | 升级应用，沿用入口、端口与原数据卷 |
| `l` / `k` | 最近日志 / 按需显示尚未使用的初始化密钥 |
| `b` / `r` / `t` | 启动 / 重启 / 停止 NodeHub |
| `n` / `q` | 修复快捷命令 / 退出菜单 |

管理器独立保存在项目目录。删除最初下载的 `nodehub-install.sh` 不影响已创建的快捷命令。只迁移可确认的旧版 NodeHub 包装脚本，不覆盖同名的其他命令。

## 升级现有部署

1. 先从网页下载数据库备份，并按[备份说明](BACKUP.md)单独保存主密钥。配置备份不能代替数据库备份。
2. 运行 `nh`，选择 `u`。在线管理器查询并校验最新正式版。从离线包直接运行安装器时使用该包版本。也可重新运行上方稳定入口，它会查找已有标准实例。
3. 在原项目操作，保留 `nodehub` 项目名和 `nodehub_nodehub-data` 数据卷。安装器先准备镜像，再备份 Compose 与 .env，最后替换服务。
4. 启动和本机验证通过后，用原网址及密码登录，核对节点、订阅、用户和探针。原生 TLS 的证书、端口和入口会保留。
5. 镜像下载、离线包或证书校验失败时，原运行配置保持不变。替换后的启动或本机检查失败时尝试恢复配置和原服务，具体结果会打印出来。

从本版开始，入口改变后可用 `nh --restore-entry` 恢复上次配置。备份目录和受限证书目录应一起保留。恢复过程也会检查端口、证书、镜像和服务，继续保留当前订阅根地址。

配置回退不恢复数据库。v0.1.16 沿用 v0.1.15 的数据格式。跨越有数据迁移的版本时，须使用升级前数据库备份恢复，并核对授权。

```sh
# 在线检查和升级，不更换入口
nh --update

# 离线包原地升级，保留入口与数据
sh /绝对路径/nodehub-v0.1.16-docker/install.sh --upgrade
```

修改入口独立执行，使用 `nh` 中的 `c` 或 `--reconfigure`。入口完全相同时保持原容器。重配不拉取、升级或降级镜像。

非交互方式只改 HTTP 直连端口时，仍需先限制新端口的入站来源，再使用 `nh --reconfigure --port 8969 --confirm-ip`。

更换域名、协议或端口后，浏览器收藏和已分发设备链接不会自动改写。同步更换 URL 的地址部分并保留原订阅授权路径，同时检查网页「系统设置」中的公开订阅根地址。

## Docker 离线安装包

在可联网的机器下载 `nodehub-v0.1.16-docker.zip` 并传到服务器。包内包含双架构预构建镜像、同一套菜单、Compose、反代示例、部署与恢复说明。服务器无需从镜像仓库下载，也无需现场构建。

```sh
unzip nodehub-v0.1.16-docker.zip
cd nodehub-v0.1.16-docker
sha256sum -c SHA256SUMS
sh ./install.sh
```

安装器按本机架构载入镜像并核对完整清单。首次安装仍默认保存到 `~/nodehub`，可将其他绝对路径传给 `install.sh`。解压包本身不会被当作数据库目录。菜单与联网安装的四种入口一致，自动签发与续期、Funnel 和公网入口检查仍需要相应网络服务。

## 在服务器面板手动使用 Compose

自动管理器适用于标准单实例部署。已有自定义 Compose、多个清单或非标准挂载时，请保留原配置并按本节合并，无需删除原服务。

### 可信网络 HTTP 示例

从对应发行版下载 `compose.ghcr.yaml`，保存为 `compose.yaml`，同目录创建 .env。

```dotenv
NODEHUB_BIND=0.0.0.0
NODEHUB_PORT=8969
COOKIE_SECURE=false
PUBLIC_BASE_URL=
NODEHUB_ENTRY=direct
NODEHUB_HOST=你的服务器IPv4或域名
NODEHUB_HTTPS_PORT=
```

```sh
docker compose pull
docker compose up -d --wait
```

面板中的项目名和容器端口保持原值，浏览器打开 `http://地址:8969/`。使用已有反代时改为 `NODEHUB_BIND=127.0.0.1`、`COOKIE_SECURE=true` 并按选择 2 配置站点。

### 手动独立 HTTPS

在同目录创建 `tls`，复制证书链为 `tls/cert.pem`、私钥为 `tls/key.pem`，限制为服务用户可读。在普通 rootful Docker 上使用 UID/GID `10001:10001`，rootless 环境按实际映射调整。再配置。

```dotenv
NODEHUB_BIND=0.0.0.0
NODEHUB_PORT=18443
COOKIE_SECURE=true
NODEHUB_ENTRY=tls
NODEHUB_HOST=panel.example.org
NODEHUB_HTTPS_PORT=18443
NODEHUB_TLS_DIR=./tls
TLS_CERT_FILE=/tls/cert.pem
TLS_KEY_FILE=/tls/key.pem
TLS_HOSTNAME=panel.example.org
```

```sh
sudo chown -R 10001:10001 ./tls
sudo chmod 700 ./tls
sudo chmod 400 ./tls/cert.pem ./tls/key.pem
docker compose up -d --wait
```

更新挂载目录中的证书和私钥后等待约 30 秒即可自动重载。普通用户无法直接改写已限制权限的副本时，通过管理员操作，或使用安装器的证书重配功能。不要提交证书、私钥、数据库或 .env。

## 网站打不开时

先运行 `nh` 选择 `d`。诊断会区分域名解析失败、连接失败、超时、TLS 握手、证书不受信任、版本或实例不匹配、首页路由错误。

| 现象 | 核对位置 |
| --- | --- |
| HTTP 可以打开，改成 https 后失败 | 选择 1 提供 HTTP。使用选择 2、3 或 4 后再访问 HTTPS |
| 自动签发失败 | 运行 `nh --cert logs`，检查域名解析、验证端口直达、DNS API 授权和 TXT 记录传播。不要连续强制签发 |
| 独立 HTTPS 无法启动 | 证书链、私钥、名称、有效期、服务用户读取权限和所选端口 |
| 反代返回 502 | 核对上游协议、端口和共享 Docker 网络。选择 2 使用 HTTP 上游 |
| 域名可达但实例标记不符 | 请求到达其他网站或 NodeHub 实例，核对反代目标 |
| 本机健康，外网超时 | 所选 TCP 端口的云安全组、防火墙、NAT 和 DNS A/AAAA 记录 |
| 已有管理员却要求重新初始化 | 检查项目名、数据卷和目录，勿继续创建账号覆盖问题 |
| 旧安装菜单仍出现 | 重新运行本页稳定入口，选择 `n` 修复持久管理器及快捷命令 |

HTTPS 入口检查失败时，管理器返回状态码 2，并明确显示待核对网址，已运行的本机服务保留。它不会把填入的域名标为已经部署成功。独立 TLS 的本机证书或首页检查失败，则属于服务验证失败，已有实例会尝试配置回退。

如只有域名但没有反代，运行 `nh` 选 `c → 1` 改为受限 HTTP，或 `c → 3` 配置独立 HTTPS，无需删除数据卷或重新初始化。

## 二进制与 systemd

从对应发行版下载 Linux AMD64 或 ARM64 程序包，在独立目录解压。直接运行时默认只监听本机，数据目录为 `./data`。

```sh
./nodehub -addr 127.0.0.1:8787 -data /var/lib/nodehub
```

独立 TLS 可使用以下参数，目录和证书需允许服务用户读取。

```sh
./nodehub -addr 0.0.0.0:18443 -data /var/lib/nodehub \
  -tls-cert /etc/nodehub/fullchain.pem \
  -tls-key /etc/nodehub/privkey.pem \
  -tls-name panel.example.org
```

启用 TLS 自动使用 Secure Cookie。先用相同证书参数加 `-check-tls` 可只检查证书。服务示例见 [nodehub.service](../deploy/nodehub.service)，按实际程序、状态目录、服务账号与入口调整。systemd 与 Docker 的管理方式分开使用。

## 订阅、探针和访问边界

面板、设备订阅和探针上报共享同一入口。登录后在「系统设置」填写客户端实际能访问的公开订阅根地址，保留 HTTPS 的自定义端口。设备 URL 中的 token 等同下载凭据，应按设备签发并妥善保管。

若只公开设备订阅，保留管理面板在可信网络，使用 [Caddyfile](../deploy/Caddyfile) 中仅放行 `/s/*` 的示例。探针通过网页下载配置并主动上报，无需开放探针侧的入站端口。操作见[面板说明](PANEL.md)。

## 官方参考

- [Let’s Encrypt 支持的域名验证方式](https://letsencrypt.org/docs/challenge-types/)
- [CertMagic 证书管理](https://github.com/caddyserver/certmagic)
- [Docker 端口发布与回环绑定](https://docs.docker.com/engine/network/port-publishing/)
- [Docker Compose 服务](https://docs.docker.com/reference/compose-file/services/)
- [Tailscale Funnel 命令、端口与授权](https://tailscale.com/docs/reference/tailscale-cli/funnel)

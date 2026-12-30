# 在 Linux 服务器上部署 NodeHub

只需要一份客户端配置时，可以打开[浏览器版](https://mini3535.github.io/nodehub/)，粘贴节点或导入本地文件。要保存节点、读取 HTTPS 订阅和给多台设备签发可更新的链接，请按下文部署自托管版。安装后可在浏览器里[配置链路、订阅用户和可选 Linux 探针](PANEL.md)。

## 服务器管理菜单

在 **Linux 服务器** 的网页终端或 SSH 运行以下命令。需要 Docker Engine 28+、Docker Compose 插件、curl 和 sha256sum。常用操作都在同一个管理菜单内。

```sh
curl -fsSL --retry 3 https://github.com/mini3535/nodehub/releases/latest/download/install-online.sh -o ~/nodehub.sh && sh ~/nodehub.sh
```

首次安装可按实际条件选择入口。

| 选择 | 所需条件 | 浏览器打开的地址 |
| --- | --- | --- |
| 3 · 直接打开网站 | IPv4 或解析到服务器的域名，加一个空闲端口。HTTP 仅供可信网络，安全组应限制来源 | http://服务器地址:8969/ |
| 1 · 对接已有 HTTPS 反代 | 已有证书和监听中的反代。可直接粘贴完整网址，单独设置上游端口 | https://panel.example.org:8443/ |
| 2 · 免自有域名 HTTPS | 自己的 Tailscale 账号，完成 Funnel 授权。公网端口可选 443、8443、10000 | https://设备名.网络名.ts.net:8443/ |

**80、443 已被占用**时，选择 3 并设置空闲端口。其他网站继续使用原端口。选择 1 前，请确认已创建 HTTPS 站点。菜单只对接已有反代，填入域名不会自动配置证书或转发。直连的域名也需先解析到服务器。

**已有服务**直接进入管理菜单。回车只查看状态，选 c 修改入口或端口，选 u 检查最新正式版并升级。修改入口沿用当前应用镜像和数据卷，账号、节点和设备授权保留。首次设置选 k 查看一次性密钥，已有管理员用 admin 和原密码登录。

**下次使用**直接打开浏览器收藏的网址。安装器自动保存独立管理脚本并创建 nh 快捷命令，名称被占用时尝试 nhub。命令目录不可用时会显示完整脚本路径。删除最初下载的 ~/nodehub.sh 不影响已创建的命令。服务器管理命令可查看网址、诊断故障、看日志、升级、启停和更换端口。关闭终端后服务继续运行。

### 选择端口与核对网址

- 命令将首次下载的脚本保存为 `~/nodehub.sh`，默认项目目录为 `~/nodehub`。可以在脚本后指定项目目录的绝对路径。检测到运行中或已停止的标准容器时，会优先使用原项目目录。
- 菜单从 Linux 本机监听列表和 Docker 映射判断 TCP 端口占用。原 NodeHub 占用自己的端口时可以保留。容器内一直使用 8787。联网安装只在拉取镜像成功后替换配置，启动、本机端口或首页检查失败时尝试回退。
- IP 直连需要设置浏览器能访问的服务器 IPv4。服务器本机的检查无法验证云防火墙或外网路由。请从客户端网络打开网址，避免在不可信网络发送明文密码和订阅。
- 反代运行在宿主机时，例如浏览器访问 `https://panel.example.org:8443/`，反代监听 8443 并将所有路径转发到 `http://127.0.0.1:8969`。Nginx 需要保留带端口的原始 Host，可设置 `proxy_set_header Host $http_host`。选择 443 时浏览器地址省略端口。仅填域名不会创建 HTTPS 站点。
- 若域名显示建设中页面，确认域名的 A、AAAA 或代理源站实际指向自己的服务器。需要保留其他网站时，可为 NodeHub 单独添加子域名。服务器检查证书、首页、健康接口版本和本次启动生成的实例标记。HTTPS 未通过时保留已启动的服务，退出码为 2。修好反代后运行 `sh ~/nodehub.sh --status` 复查，无需重装。

### 网站打不开时

先从服务器管理菜单选 d，或执行以下命令。诊断不会拉取镜像或重建服务，也不会显示密码和初始化密钥。

```sh
nh --diagnose
```

| 诊断位置 | 常见原因与处理 |
| --- | --- |
| 本机健康检查失败 | 查看容器日志、端口映射和容器运行状态，先恢复本机服务 |
| 域名无法解析 | 核对 A、AAAA 记录，确认使用浏览器能访问的域名 |
| 端口没有接受连接 | 核对 HTTPS 反代是否监听这个端口，以及云安全组和端口映射 |
| TLS 握手失败或连接关闭 | 该端口可能只提供 HTTP，或 HTTPS 站点未正确配置。端口号本身不能启用 TLS |
| 证书不受信任或域名不匹配 | 使用该域名对应的有效证书，不要跳过证书检查 |
| 页面可达但标记不匹配 | 可能打开了占位站、其他网站或另一台 NodeHub，核对 DNS 和反代目标 |

HTTPS 验证失败时会显示“网站尚未就绪”，退出码为 2。服务和原数据保留。先修复入口，再运行 nh --status 即可复查。

需要改成直连时，在可信网络将选用端口的 TCP 来源限制到自己的 IP，打开菜单选 c → 3，填写服务器 IP 或域名和端口，确认后打开显示的 **http://** 地址。无需下载镜像或重新安装。要保留公网 HTTPS，可修好已有反代，或选 c → 2 配置 Funnel。

### 反向代理也在 Docker 容器内

反代容器内的 127.0.0.1 指向反代容器自身。在 1Panel、Nginx Proxy Manager 等容器化环境里，可将反代容器加入 nodehub_default 网络，上游填写 http://nodehub:8787。浏览器 HTTPS 端口与容器间上游端口分别配置，后者固定为 8787。

```sh
# 用实际的反代容器名替换最后一个参数。
docker network connect nodehub_default REVERSE_PROXY_CONTAINER
```

为避免反代容器重建后丢失连接，建议在反代自身的 Compose 配置中声明 nodehub_default 为 external 网络。修改自有反代项目时保留其原网络，继续连接其他站点。NodeHub 的主机发布端口仍可绑定 127.0.0.1。

反代需转发全部路径，并保留带端口的原始 Host。Nginx 可设置 proxy_set_header Host $http_host 与 proxy_set_header X-Forwarded-Proto $scheme。同机宿主机反代继续使用菜单给出的 http://127.0.0.1:上游端口。

### 选择 Tailscale Funnel

1. 在服务器安装 Tailscale 和 jq，确认 GNU coreutils 的 `timeout` 可用。用 `tailscale up` 按提示登录你自己的账号。可通过 `tailscale status` 检查连接。账号需要具备该设备的管理权限，网络需允许 MagicDNS、HTTPS 证书和 Funnel。详见 [Tailscale 官方说明](https://tailscale.com/kb/1311/tailscale-funnel)。
2. 选择 2，输入公网 HTTPS 端口和本机端口。默认分别为 443 和 8787。公网端口也可选 8443 或 10000。若已有 Serve 或 Funnel 占用该公网端口，请换一个空闲端口。安装过程中请勿同时修改 Tailscale 配置。
3. 输入 `yes` 确认公网开放。按 Tailscale 的提示在浏览器授权。安装器不读取账号密码，不需要将授权密钥写入项目。NodeHub 只绑定回环地址，启用安全 Cookie。公网访客可以打开登录页，首次设置仍需要一次性密钥。请使用独立的强密码。
4. 若 HTTPS 暂未通过验证，菜单显示待验证地址并以状态码 2 退出。公网入口可能已生效。请检查 `tailscale funnel status`，等待 DNS 和证书生效，再通过外部网络访问。服务器自身可能通过内网 DNS 访问，不能据此确认其他网络也能打开。

**已有实例或授权中断**时无需重装。先在原目录确认 `.env` 中 `NODEHUB_BIND=127.0.0.1`、`COOKIE_SECURE=true`，执行 `docker compose up -d --wait`。核对 `docker compose port nodehub 8787` 与下方上游一致，再用 `tailscale serve status` 检查公网端口未被占用。确认要公开整个面板后执行以下命令。自定义端口时按实际值替换。

```sh
tailscale funnel --bg --https=443 --set-path=/ http://127.0.0.1:8787
tailscale funnel status
```

**关闭公网入口**前先核对它仍指向 NodeHub。后台入口可随 Tailscale 重启恢复。停用或迁移容器前请关闭该入口，避免其他程序复用本机端口时被意外公开。通过此地址签发的设备链接也会停止访问。

```sh
tailscale funnel --bg --https=443 --set-path=/ off
tailscale funnel status
```

## Docker 离线安装包

离线包与在线安装使用同一菜单和相同的系统依赖。将 [双架构 ZIP](https://github.com/mini3535/nodehub/releases/download/v0.1.11/nodehub-v0.1.11-docker.zip) 和 [SHA256SUMS](https://github.com/mini3535/nodehub/releases/download/v0.1.11/SHA256SUMS) 下载到同一空目录，可以在联网设备上下载后转到服务器。以下命令适用于 Linux。

```sh
sha256sum -c --ignore-missing SHA256SUMS
unzip nodehub-v0.1.11-docker.zip
cd nodehub-v0.1.11-docker
sh install.sh
```

首次安装选 1、2 或 3 设置浏览器入口。安装和升级会核对包内文件并按架构载入本地镜像，不需要从 GitHub 下载镜像或清单。HTTPS 验证需要访问配置的站点，Funnel 仍需要联网并授权。

请保留解压目录供离线升级使用。日常通过自动创建的 nh 命令管理服务。新项目默认写入 `~/nodehub`，与安装包分开保存。已有标准部署会复用原目录和数据卷。离线升级时将新包解压到另一个空目录，运行新包里的 `sh install.sh` 并选 `u`。容器已移除时，将原项目目录的绝对路径作为第一个参数传入。

## 用容器仓库镜像安装

[GitHub 容器仓库](https://github.com/mini3535/nodehub/pkgs/container/nodehub) 中的 `ghcr.io/mini3535/nodehub:0.1.11` 支持 Linux AMD64 和 ARM64。在线版 Compose 固定版本，不在服务器上编译。使用新的空目录，在该目录下执行以下命令。

```sh
curl -fL https://github.com/mini3535/nodehub/releases/download/v0.1.11/compose.ghcr.yaml -o compose.yaml
docker compose pull
docker compose up -d --wait
docker compose exec nodehub /nodehub -show-setup-key
```

使用服务器自带的 Docker 管理面板时，可新建 Compose 项目，将在线文件内容粘贴进去，再用项目的变量设置或 `.env` 选择[浏览器入口](#部署后打开网站)。首次设置时，可在服务器面板的容器执行功能中运行 `/nodehub -show-setup-key`，也可用服务器终端执行上面的 Compose 命令。平时直接在浏览器使用 NodeHub。

## 单独载入镜像或从本机构建

在服务器运行 `uname -m`。`x86_64` 选 `linux-amd64`，`aarch64` 或 `arm64` 选 `linux-arm64`。下面以 AMD64 为例。

**单独载入镜像**时，把对应的 `.docker.tar.gz`、`compose.yaml` 与发行版的 `SHA256SUMS` 放在同一目录。

```sh
sha256sum -c --ignore-missing SHA256SUMS
docker load -i nodehub-v0.1.11-linux-amd64.docker.tar.gz
docker compose up -d --wait --no-build --pull never
docker compose exec nodehub /nodehub -show-setup-key
```

**使用 Linux 程序包**时，把 `.tar.gz` 与 `SHA256SUMS` 放在同一目录，核对后解压。可选择在解压目录内离线构建镜像，或按下文使用 systemd。

```sh
sha256sum -c --ignore-missing SHA256SUMS
tar -xzf nodehub-v0.1.11-linux-amd64.tar.gz
cd nodehub-v0.1.11-linux-amd64
```

离线构建镜像运行 `docker compose up -d --build --wait`。包内的 Dockerfile 会复制预编译程序和许可文件。在源码仓库中运行同一命令会联网获取编译工具和依赖。首次启动后用 `docker compose exec nodehub /nodehub -show-setup-key` 读取密钥。

## 检查容器和持久化

```sh
docker compose ps
docker compose exec nodehub /nodehub -healthcheck
docker compose logs --tail 40 nodehub
```

Compose 默认将管理端口绑定至宿主机的 `127.0.0.1:8787`，进程使用 UID/GID `10001:10001`，根文件系统只读。持久数据默认在命名卷 `nodehub_nodehub-data`。若自定义目录挂载，请确认该用户有写权限。`docker compose down` 保留数据卷，勿使用 `down -v`。首次使用请配置下方的浏览器入口。

## 二进制与 systemd

前台运行可直接用 `./nodehub -addr 127.0.0.1:8787 -data ./data -setup-key`，另一个终端用 `./nodehub -data ./data -show-setup-key` 读取密钥。若要开机启动，在使用 systemd 的主机上安装下列文件。

```sh
sudo install -m 0755 nodehub /usr/local/bin/nodehub
sudo install -m 0644 deploy/nodehub.service /etc/systemd/system/nodehub.service
sudo systemctl daemon-reload
sudo systemctl enable --now nodehub
sudo systemctl status nodehub
sudo /usr/local/bin/nodehub -data /var/lib/nodehub -show-setup-key
```

服务使用 `DynamicUser` 和 `StateDirectory=nodehub`。可选环境文件为 `/etc/nodehub/nodehub.env`，修改后执行 `sudo systemctl restart nodehub`。如需单独挂载主密钥，请给服务进程提供可读的密钥文件。主密钥必须是 32 字节的无填充 Base64URL 文本，已有数据库只可使用原始密钥。

## 部署后打开网站

### 用 HTTPS 域名访问完整面板

1. 将自己的域名解析到服务器。若添加了 IPv6 记录，确认反代也能经 IPv6 访问。
2. 在 Compose 项目目录的 `.env` 中设置 `COOKIE_SECURE=true`。保留 `NODEHUB_BIND=127.0.0.1`，同机反代可直接连接。编辑已有配置时保留其余设置。
3. 在服务器现有的反向代理中新建站点，开启 HTTPS，将所有路径转发到 `http://127.0.0.1:8787`，保留原始 Host 和 Origin。使用宿主机 Caddy 时，可将 [完整面板示例](../deploy/Caddyfile.panel) 合并到配置，替换域名后重新加载。如果反代也在容器内，需使用共享网络和上游地址，例如 `http://nodehub:8787`。反代容器内部的回环地址指向其自身。
4. 在服务器运行 `docker compose up -d --wait` 应用配置。启动后在服务器用 `curl -fsS http://127.0.0.1:8787/healthz` 检查上游。确认域名和证书可用后，在浏览器打开自己的 `https://域名/`。外网只需访问反代入口，8787 可保持本机绑定。使用公网证书时按反代的验证方式开放所需端口。

### 用服务器 IP 直连

适用于可信内网，或已将入站来源限制为自己 IP 的环境。此方式使用明文 HTTP，管理员密码、会话和配置都经过明文通道。请勿在不可信网络使用。

在服务器所在网络或云安全组中限制 TCP 8787 的入站来源，再把以下值合并到项目目录的 `.env`，或填进服务器 Docker 面板的项目变量。

```dotenv
NODEHUB_BIND=0.0.0.0
NODEHUB_PORT=8787
COOKIE_SECURE=false
```

服务器运行 `docker compose up -d --wait` 后，在浏览器打开 `http://服务器IPv4:8787/`。修改 `NODEHUB_PORT` 后，请同步修改访问地址、防火墙或反代上游。Docker 发布端口时会管理宿主机转发规则。请确认限制确实作用于发布端口，例如核对云安全组，并从外部网络检查。

### 完成首次设置

在服务器的项目目录运行 `docker compose exec nodehub /nodehub -show-setup-key`。在浏览器的初始化界面填入密钥，设置至少 12 个字符的管理员密码。完成后一次性密钥失效。请勿截图分享密钥。已有管理员时，继续使用原密码登录。

### 保持面板仅供私下管理

如需保留本机绑定并通过 SSH 隧道访问，在管理设备上运行以下命令，将示例账号和地址换成服务器的实际值。

```sh
ssh -N -L 18788:127.0.0.1:8787 user@server.example.org
```

保持隧道运行，浏览器打开[本机隧道入口](http://127.0.0.1:18788/)。本机 HTTP 隧道管理时保留 `COOKIE_SECURE=false`。

## 订阅用户和探针的入口

管理员和订阅用户使用同一登录网址。订阅用户从「我的订阅」管理授权。请通过 HTTPS 传输账号和设备链接。若用户需要登录，反代需要转发完整面板，不能只开放下载路径。

在目标 Linux 主机上运行可选探针时，需要从该主机访问面板根地址。反代需转发 `POST /api/probes/report`，保留 `Authorization`、`X-NodeHub` 和 `Content-Type`。避免将请求重定向到另一个域名。探针无需额外监听端口，可使用[服务器 Docker 面板或 Linux 程序部署](PANEL.md#接入-linux-探针)。

## 设备订阅地址

若从客户端可达的 HTTPS 管理域名打开面板，「订阅地址」留空即可使用当前站点。要让管理和下载使用不同域名，可以使用[仅下载的 Caddy 示例](../deploy/Caddyfile)。它只公开 `GET /s/*` 和 `HEAD /s/*`，其他路径返回 404。在「系统设置 → 订阅地址」填写实际的 HTTPS 根地址，再为设备签发链接。此前配置过订阅地址时，切换域名应在此处核对。隧道地址和服务器回环地址无法供其他设备访问。

应用、反向代理、CDN 和监控日志都不应记录完整下载路径或查询参数。保持私有响应不缓存。设备 URL 持有者可以下载节点凭据。

## 升级现有部署

### 用菜单升级

在服务器重新运行[管理菜单](#服务器管理菜单)的下载命令。默认项目 `nodehub` 有容器时，安装脚本会从 Docker 查找原清单，即使你在另一个目录执行也会回到原目录。容器已移除时，请将原清单所在目录的绝对路径作为第一个参数传入。升级前建议另行[备份数据库和主密钥](BACKUP.md)。

v0.1.11 沿用 v0.1.10 的数据格式。原管理入口、节点、订阅、设备链接与探针配置可继续使用。探针采样表和用户、链路相关字段自 v0.1.8 起加入，跨多个版本升级前请先备份。

在线升级使用菜单 u 或 nh --update，会检查 GitHub 最新正式版并核对安装脚本的校验值，继续使用原入口、端口和数据卷。直接运行旧安装包的 --upgrade 只会使用该包的固定版本。旧脚本不会覆盖更新版本的应用。离线升级请运行新版离线包并选 u。

只修改地址或端口时使用菜单 c，或以下命令。会复用当前已安装镜像，不下载发行文件，也不拉取镜像。入口没有变化时保持原容器运行。

```sh
nh --reconfigure --domain https://panel.example.org:8443/ --port 8969
```

同机反代上游设为 http://127.0.0.1:8969。容器化反代请参阅上方的共享网络说明。已有 Funnel 在切换入口或修改上游前，应先核对并关闭原公网转发。更换浏览器入口后，若订阅也使用旧域名或端口，请核对系统设置中的订阅地址，更新客户端链接的主机和端口并保留原授权路径。

- 支持 v0.1.1 至 v0.1.11 的标准清单。在线脚本使用 GHCR，离线包使用内置镜像。自定义清单、项目名、挂载或额外环境变量请按下方步骤合并。
- 保留 `nodehub_nodehub-data`、管理员密码、节点和设备链接。容器重建时服务短暂中断，需要重新登录。仅剩带有正确项目标签的数据卷时，请用新版安装包的 --upgrade 和显式入口重建容器。只有清单或网络时，显式指定升级和入口会新建空卷，请先确认数据位置。
- 拉取成功才会替换配置。原清单和 `.env` 备份在项目目录的 `.nodehub-backup.*` 中。这是配置备份，数据库和主密钥需要单独备份。启动检查失败会还原配置，若原容器正在运行且有原清单，还会尝试启动旧服务。请核对输出中的实际端口和 HTTPS 验证结果。
- 本机检查成功后，原项目目录中可识别的官方旧版 `install-online.sh` 或 `install.sh` 会先备份，再链接到当前菜单。自定义脚本和已有符号链接保留原样。管理命令使用项目目录内的独立脚本，离线升级仍需保留离线包。

### 手动合并自定义配置

从旧版升级时，在原来的项目目录操作，先[备份数据库和主密钥](BACKUP.md)。保留原 `.env`、Compose 项目名和数据卷。默认卷名为 `nodehub_nodehub-data`。如果之前改过端口、挂载或其他服务设置，请将自定义项合并到新 Compose 文件。

在线镜像用户可下载新版清单进行核对，然后替换原文件。下面假设之前使用的是 `compose.ghcr.yaml`，若实际文件名为 `compose.yaml`，请替换命令中的对应文件名。

```sh
cp -n compose.ghcr.yaml compose.ghcr.yaml.before-v0.1.11
curl -fL https://github.com/mini3535/nodehub/releases/download/v0.1.11/compose.ghcr.yaml -o compose.ghcr.yaml.new
# 核对 .new 文件并合并自定义设置后，再替换旧文件。
mv compose.ghcr.yaml.new compose.ghcr.yaml
docker compose -f compose.ghcr.yaml pull
docker compose -f compose.ghcr.yaml up -d --wait
```

离线镜像用户先校验并载入同架构新版镜像，然后在原目录更新 `compose.yaml`，运行 `docker compose up -d --wait --no-build --pull never`。检查容器健康后，用原管理员密码登录，核对节点、订阅和已有设备链接。勿使用 `docker compose down -v`。

## 配置速查

Docker 项目使用 `NODEHUB_BIND` 和 `NODEHUB_PORT` 控制宿主机发布入口，容器内端口保持 8787。以下是服务进程的设置。

| 启动参数 | 环境变量 | 行为 |
| --- | --- | --- |
| `-addr` | `ADDR`，其次 `PORT` | 默认 `127.0.0.1:8787`。只填端口时绑定本机 |
| `-data` | `DATA_DIR` | 默认 `./data`，容器为 `/data` |
| `-key-file` | `KEY_FILE` | 可选外部主密钥，缺省自动创建 `master.key` |
| `-setup-key` | `REQUIRE_SETUP_KEY` | 首次初始化使用一次性密钥。非回环、启用安全 Cookie 或指定公开根地址时强制要求 |
| `-secure-cookie` | `COOKIE_SECURE` | 通过 HTTPS 管理时启用 |
| `-public-url` | `PUBLIC_BASE_URL` | 只用于首次创建数据库，后续在系统设置修改。禁止路径、用户名、查询和片段 |
| `-healthcheck` | 无 | 向本机服务检查 `/healthz`，成功退出码为 0 |
| `-probe ./probe.json` | 无 | Linux 独立探针模式，仅运行资源采集和上报，需单独使用 |
| `-version` | 无 | 打印版本并退出 |

## 常见问题

- **容器健康但浏览器无法打开**。运行 `docker compose port nodehub 8787` 检查映射。若显示 `127.0.0.1`，需要同机反代或隧道。IP 直连还要核对实际端口、云安全组和入站来源。域名方式请核对 DNS、证书与反代上游。
- **来源校验失败**。确认反代保留原始 Host，端口和协议正确。启用安全 Cookie 时管理页需要 HTTPS。
- **设备收到 404**。核对下载域名、转发路径、链接是否过期或已被撤销，必要时重发。不要将完整链接写入日志。
- **空组无法发布**。检查分组内节点是否启用、是否被手动移出。之前成功发布的快照保持不变。
- **解密失败或目录已占用**。核对密钥和数据目录，确认只有一个实例。不要删除数据库或重新生成原始密钥。参见[恢复说明](BACKUP.md)。


## 转换页的网络需求

粘贴、文件和节点库转换在本实例完成，运行时无需第三方转换服务。使用「读取并预览」时，服务器需要解析域名、访问目标公网 HTTPS 端口，并具备准确的系统时间。上游返回网页、过期证书、重定向或内网地址时会停止读取。也可以改用离线文件。无需为此公开管理 API 或额外端口。

## 部署方式参考

本版参考 [Beszel 安装文档](https://beszel.dev/guide/getting-started)、[Komari 安装文档](https://www.komari.wiki/en/install/quick-start) 中的独立服务、固定端口和持久化部署方式，并按照 [Docker Compose 网络文档](https://docs.docker.com/compose/how-tos/networking/) 说明容器间使用服务名访问。安装、入口重配、服务状态和程序升级分别处理。

参考用于梳理流程，没有复制这些项目的代码。NodeHub 管理容器无需挂载 Docker socket。

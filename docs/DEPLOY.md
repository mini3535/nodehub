# 在 Linux 服务器上部署 NodeHub

只需要一份客户端配置时，可以打开[浏览器版](https://mini3535.github.io/nodehub/)，粘贴节点或导入本地文件。要保存节点、读取 HTTPS 订阅和给多台设备签发可更新的链接，请按下文部署自托管版。

## 选择安装方式

| 使用场景 | 需要的文件 |
| --- | --- |
| 已安装 Docker，希望一次下载完成部署 | [双架构 Docker 离线包](https://github.com/mini3535/nodehub/releases/download/v0.1.1/nodehub-v0.1.1-docker.zip) |
| 服务器可访问 GitHub 容器仓库 | [在线 Compose 文件](https://github.com/mini3535/nodehub/releases/download/v0.1.1/compose.ghcr.yaml)，由 Docker 选择架构 |
| 已有离线镜像文件 | [本地 Compose 文件](https://github.com/mini3535/nodehub/releases/download/v0.1.1/compose.yaml) 和对应的 `.docker.tar.gz` |
| 直接运行或使用 systemd | 对应架构的 [Linux 程序包](https://github.com/mini3535/nodehub/releases/tag/v0.1.1) |

以下命令用于首次安装，每次选一种方式即可。已有实例先[备份数据库与主密钥](BACKUP.md)。默认项目名为 `nodehub`，请保留数据卷。网页静态站点不能充当设备订阅服务器。

## Docker 离线安装包

需要 Docker Engine 和支持 `up --wait` 的 Compose 插件。将 ZIP 和 [SHA256SUMS](https://github.com/mini3535/nodehub/releases/download/v0.1.1/SHA256SUMS) 下载到同一空目录，可以在联网设备上下载后转到服务器。以下命令适用于 Linux。

```sh
sha256sum -c --ignore-missing SHA256SUMS
unzip nodehub-v0.1.1-docker.zip
cd nodehub-v0.1.1-docker
sh install.sh
docker compose exec nodehub /nodehub -show-setup-key
```

脚本核对包内校验清单，检测 Docker 服务端架构，从本地载入对应镜像，启动服务并等待健康检查。若已存在同名项目的容器，会在载入镜像前停止。脚本不会联网拉取镜像，也不会输出初始化密钥。密钥只在本机可信终端读取一次，完成设置后失效。

## 用容器仓库镜像安装

[GitHub 容器仓库](https://github.com/mini3535/nodehub/pkgs/container/nodehub) 中的 `ghcr.io/mini3535/nodehub:0.1.1` 支持 Linux AMD64 和 ARM64。在线版 Compose 固定版本，不在服务器上编译。使用新的空目录，在该目录下执行以下命令。

```sh
curl -fL https://github.com/mini3535/nodehub/releases/download/v0.1.1/compose.ghcr.yaml -o compose.yaml
docker compose pull
docker compose up -d --wait
docker compose exec nodehub /nodehub -show-setup-key
```

## 单独载入镜像或从本机构建

在服务器运行 `uname -m`。`x86_64` 选 `linux-amd64`，`aarch64` 或 `arm64` 选 `linux-arm64`。下面以 AMD64 为例。

**单独载入镜像**时，把对应的 `.docker.tar.gz`、`compose.yaml` 与发行版的 `SHA256SUMS` 放在同一目录。

```sh
sha256sum -c --ignore-missing SHA256SUMS
docker load -i nodehub-v0.1.1-linux-amd64.docker.tar.gz
docker compose up -d --wait --no-build --pull never
docker compose exec nodehub /nodehub -show-setup-key
```

**使用 Linux 程序包**时，把 `.tar.gz` 与 `SHA256SUMS` 放在同一目录，核对后解压。可选择在解压目录内离线构建镜像，或按下文使用 systemd。

```sh
sha256sum -c --ignore-missing SHA256SUMS
tar -xzf nodehub-v0.1.1-linux-amd64.tar.gz
cd nodehub-v0.1.1-linux-amd64
```

离线构建镜像运行 `docker compose up -d --build --wait`。包内的 Dockerfile 会复制预编译程序和许可文件。在源码仓库中运行同一命令会联网获取编译工具和依赖。首次启动后用 `docker compose exec nodehub /nodehub -show-setup-key` 读取密钥。

## 检查容器和持久化

```sh
docker compose ps
docker compose exec nodehub /nodehub -healthcheck
docker compose logs --tail 40 nodehub
```

Compose 将管理端口绑定至宿主机的 `127.0.0.1:8787`，进程使用 UID/GID `10001:10001`，根文件系统只读。持久数据默认在命名卷 `nodehub_nodehub-data`。若自定义目录挂载，请确认该用户有写权限。`docker compose down` 保留数据卷，勿使用 `down -v`。首次使用请继续阅读下方的管理入口和设备下载设置。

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

## 管理面板和设备下载分开

首次打开管理面板时，填写上一步显示的一次性初始化密钥，设置至少 12 个字符的管理员密码。完成后 `setup.key` 失效。不要将初始化密钥或主密钥发给客户端。

推荐使用 SSH 隧道。在自己电脑上运行并保持终端打开，将示例账号和地址换成实际服务器。

```sh
ssh -N -L 18788:127.0.0.1:8787 user@server.example.org
```

浏览器打开 [本机隧道入口](http://127.0.0.1:18788/)。如果本地端口被占用，改用其他空闲端口。管理页使用本机 HTTP 隧道时保留 `COOKIE_SECURE=false`。若管理域名由 HTTPS 反向代理提供，设置 `COOKIE_SECURE=true`，确保保留原始 Host 和 Origin，只允许受信任的管理来源访问。

要让其他设备下载，将自己的域名解析到服务器，替换 [Caddy 示例](../deploy/Caddyfile) 中的域名并合并到已有配置。示例假设 Caddy 直接运行在宿主机上，只公开 `GET /s/*` 与 `HEAD /s/*`，其他路径返回 404。在面板「系统设置 → 订阅地址」填 `https://sub.example.org` 形式的实际根地址，保存后再签发设备链接。留空时面板会使用浏览器的来源，SSH 隧道的本机地址不能供其他设备使用。

应用、反向代理、CDN 和监控日志都不应记录完整下载路径或查询参数。保持私有响应不缓存。设备 URL 持有者可以下载节点凭据。

## 配置速查

| 启动参数 | 环境变量 | 行为 |
| --- | --- | --- |
| `-addr` | `ADDR`，其次 `PORT` | 默认 `127.0.0.1:8787`。只填端口时绑定本机 |
| `-data` | `DATA_DIR` | 默认 `./data`，容器为 `/data` |
| `-key-file` | `KEY_FILE` | 可选外部主密钥，缺省自动创建 `master.key` |
| `-setup-key` | `REQUIRE_SETUP_KEY` | 首次初始化使用一次性密钥。非回环、启用安全 Cookie 或指定公开根地址时强制要求 |
| `-secure-cookie` | `COOKIE_SECURE` | 通过 HTTPS 管理时启用 |
| `-public-url` | `PUBLIC_BASE_URL` | 只用于首次创建数据库，后续在系统设置修改。禁止路径、用户名、查询和片段 |
| `-healthcheck` | 无 | 向本机服务检查 `/healthz`，成功退出码为 0 |
| `-version` | 无 | 打印版本并退出 |

## 常见问题

- **来源校验失败**。确认反代保留原始 Host，端口和协议正确。启用安全 Cookie 时管理页需要 HTTPS。
- **设备收到 404**。核对下载域名、转发路径、链接是否过期或已被撤销，必要时重发。不要将完整链接写入日志。
- **空组无法发布**。检查分组内节点是否启用、是否被手动移出。之前成功发布的快照保持不变。
- **解密失败或目录已占用**。核对密钥和数据目录，确认只有一个实例。不要删除数据库或重新生成原始密钥。参见[恢复说明](BACKUP.md)。


## 转换页的网络需求

粘贴、文件和节点库转换在本实例完成，运行时无需第三方转换服务。使用「读取并预览」时，服务器需要解析域名、访问目标公网 HTTPS 端口，并具备准确的系统时间。上游返回网页、过期证书、重定向或内网地址时会停止读取。也可以改用离线文件。无需为此公开管理 API 或额外端口。

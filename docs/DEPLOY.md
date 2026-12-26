# 在 Linux 服务器上部署 NodeHub

先在服务器运行 `uname -m`。`x86_64` 选 `linux-amd64`，`aarch64` 或 `arm64` 选 `linux-arm64`。将对应发行包和 `SHA256SUMS` 放在同一目录，先核对来源与摘要。下面以 AMD64 为例。

```sh
sha256sum -c --ignore-missing SHA256SUMS
tar -xzf nodehub-v0.1.1-linux-amd64.tar.gz
cd nodehub-v0.1.1-linux-amd64
```

## A. Docker Compose

在解压目录运行。发行包自带预编译程序，容器运行层从空镜像开始，只包含必要文件。源码 ZIP 使用多阶段构建，需要联网获取工具链镜像和依赖。建议使用支持 BuildKit 的 Docker 与 Compose 插件。

```sh
docker compose up -d --build
docker compose exec nodehub /nodehub -show-setup-key
docker compose exec nodehub /nodehub -healthcheck
```

若使用预构建 Docker 镜像包，请将对应 `.docker.tar.gz` 与 `compose.yaml` 放在同一目录，改用下面的命令。镜像和程序包是两种安装路径，选一种即可。

```sh
docker load -i nodehub-v0.1.1-linux-amd64.docker.tar.gz
docker compose up -d --no-build --pull never
docker compose exec nodehub /nodehub -show-setup-key
```

Compose 默认把宿主机端口绑定至 `127.0.0.1:8787`，进程使用 UID/GID `10001:10001`，根文件系统只读，持久数据在命名卷 `nodehub_nodehub-data`。若自定义目录挂载，请确认该用户有写权限。通过 `docker compose logs --tail 40 nodehub` 查看启动情况，`docker compose down` 保留命名卷。不要用 `down -v` 删除数据卷。

## B. 二进制与 systemd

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

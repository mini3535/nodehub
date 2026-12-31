# 参与开发

NodeHub 面向单机部署，由一名管理员管理节点和订阅用户。请用虚构凭据和 `.invalid` 域名复现问题。真实节点、设备链接或数据库请勿上传。项目以 Go 1.27、Node.js 24、npm、Python 3.9 以上为构建环境。macOS 和 Linux 可直接开发。

## 开发与测试

```sh
(cd web && npm ci && npm run build)
go mod verify
go vet ./...
go test -race -count=1 ./...
go build -trimpath -o bin/nodehub .
./bin/nodehub -demo
```

开发时另开终端，在 `web` 下运行 `npm run dev`。Vite 仅绑定回环地址，将 `/api` 和 `/s/` 转发至本机 8787。修改静态界面后重新运行 `npm run build` 并构建 Go 程序。忽略构建目录，源仓库不提交 `web/dist`。`npm run format` 用于统一格式。

浏览器测试会自建临时数据库并启动独立回环进程。已安装 Chrome 时运行以下命令。

```sh
(cd web && CHROME_CHANNEL=chrome npm run test:browser)
```

也可在 `web` 中运行 `npx playwright install chromium` 并使用 `npm run test:browser`。运行两套浏览器测试时，可先在该目录执行 `npx playwright install webkit`，再使用 `NODEHUB_BROWSER=webkit npm run test:browser` 和 `NODEHUB_BROWSER=webkit npm run test:pages`。若使用非默认二进制，设置绝对路径 `NODEHUB_BIN`。

通过 `MIHOMO_BIN` 显式指定独立安装的可执行文件后，可以进行真实内核配置检查和本地 Provider 加载测试。该测试使用临时工作目录、Unix socket 和回环地址，不要求客户端的常驻控制端口。设置 `SINGBOX_BIN` 可检查生成的完整 sing-box 配置。HTTPS 测试使用隔离的本地 TLS 服务与虚构响应。

```sh
MIHOMO_BIN=/absolute/path/to/mihomo SINGBOX_BIN=/absolute/path/to/sing-box go test -count=1 -v ./internal/...
go run ./scripts/loadcheck -bin ./bin/nodehub -idle 5m
```

资源测试使用独立实例和临时目录，仅在 Linux 上读取进程 RSS 数据。测试不应指向生产服务。

## 代码布局

- `internal/catalog` 管理节点规范化、导入、查重、策略校验和各客户端格式生成。仅处理允许的字段。
- `internal/panel` 管理访问、目录、发布、快照和恢复。管理员写操作检查版本号，使用同一个 SQLite 事务更新目录和快照。订阅用户操作在事务中重新检查账号与资源授权。
- `internal/probe` 是 Linux 资源采集与上报程序。采样保存在独立的加密表中，心跳不影响面板草稿版本。
- `web/src` 是 Vue 3 界面。管理清单和预览隐藏凭据。编辑单条节点、复制或下载转换结果、客户端实际下载会读取完整参数。
- `deploy` 包含运行时镜像、服务管理与反向代理示例。`scripts` 存放发行及测试工具。

## 测试浏览器版

浏览器版由 `cmd/browser` 将 `internal/catalog` 编译为 WebAssembly，独立 Worker 在页面内存中完成转换。文件和粘贴内容只在本地解析。另有跨窗口接收测试，执行前先按上文构建面板和 `bin/nodehub`，准备浏览器。

```sh
(cd web && npm run build:pages && npm run test:pages)
```

输出位于 `web/dist-pages/`。测试在仓库子路径加载资源，然后断网，核对五种导出、脱敏预览、文件导入、筛选和移动布局。随后在另一随机回环端口启动临时正式面板，核对取消、登录、筛选、签发、下载、撤销、二维码及导入地址。设置 `MIHOMO_BIN` 或 `VERGE_MIHOMO_BIN` 可检查实际下载的 YAML。使用 `NODEHUB_PAGES_URL=https://mini3535.github.io/nodehub/` 可测试实际部署。测试使用虚构输入。

## 构建发行包

修改服务器菜单时只需编辑 `scripts/install-online.sh`。运行 `python3 scripts/check-online.py -v` 检查交互、升级、端口和离线包。打包时只切换镜像来源，`scripts/check-package.py` 会逐字核对其余代码是否一致。

在仓库根目录运行 `./scripts/release.sh`。默认输出目录为 `.release`，也可以把空目录路径作为第一个参数传入。设置 `BROWSER_TEST=1` 可同时执行浏览器测试。设置 `DOCKER_IMAGES=1` 后使用 Docker Buildx 导出标准版与浏览器授权版各双架构镜像与整合安装包，不会修改本地镜像标签或推送到镜像仓库。新增源码路径时请同步更新 `scripts/archive.py` 的打包清单。

GitHub Actions 在主分支测试通过后更新 Pages。手动运行 `build-and-test` 会额外生成并检查发行包，归档可从该次运行的 `release-files` 下载。推送与程序版本匹配的 `v主版本.次版本.修订号` 标签会在测试通过后将同四份镜像发布到 GHCR。只给镜像发布任务授予包写入权限。发行前核对 `SHA256SUMS`，再将本次标签构建的完整文件集上传到对应的 GitHub Release。

修改依赖时更新锁文件和 `THIRD_PARTY_NOTICES.txt`。提交前补充字段校验、数据迁移或回退的测试，核对兼容性说明。不要把未实测的客户端或系统标记为通过。

## 本地验证 ACME

普通 `go test ./...` 不连接公网证书机构。已构建网页后，可在测试机启动临时 Pebble，使用回环地址的 TCP 9080、9443、14000、15000 和临时 DNS 端口。无需真实域名或云账号。测试完成后进程退出。

```sh
version=v2.10.3
work=$(mktemp -d)
GOBIN="$work" go install "github.com/letsencrypt/pebble/v2/cmd/pebble@$version"
export PEBBLE_ROOT="$(go env GOMODCACHE)/github.com/letsencrypt/pebble/v2@$version"
NODEHUB_PEBBLE="$work/pebble" go test -race -count=1 -run '^TestPebble$' .
```

## Cloudflare 官方 CLI 回归

在 cloudflare 目录运行 npm ci --omit=dev --omit=optional --ignore-scripts，然后在仓库根目录运行 python3 scripts/check-cloudflare.py。测试以网络替身覆盖固定版本官方 CLI 的设备授权、保存、刷新、TXT 操作和撤销，使用虚构凭据。测试将两个版本的 Undici 全局分发器固定到替身，未知请求会失败，不需要云账号。Go 测试覆盖域名范围、环境隔离与授权链接预填，Pebble 的 dns-browser 用例检查新提供器的实际签发与强制续期。

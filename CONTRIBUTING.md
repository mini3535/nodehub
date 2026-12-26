# 参与开发

NodeHub 面向单机、单管理员场景。请用虚构凭据和 `.invalid` 域名复现问题。真实节点、设备链接或数据库请勿上传。项目以 Go 1.27、Node.js 24、npm、Python 3.9 以上为构建环境。macOS 和 Linux 可直接开发。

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

也可在 `web` 中运行 `npx playwright install chromium` 并使用 `npm run test:browser`。若使用非默认二进制，设置绝对路径 `NODEHUB_BIN`。

通过 `MIHOMO_BIN` 显式指定独立安装的可执行文件后，可以进行真实内核配置检查和本地 Provider 加载测试。该测试使用临时工作目录、Unix socket 和回环地址，不要求客户端的常驻控制端口。设置 `SINGBOX_BIN` 可检查生成的完整 sing-box 配置。HTTPS 测试使用隔离的本地 TLS 服务与虚构响应。

```sh
MIHOMO_BIN=/absolute/path/to/mihomo SINGBOX_BIN=/absolute/path/to/sing-box go test -count=1 -v ./internal/...
go run ./scripts/loadcheck -bin ./bin/nodehub -idle 5m
```

资源测试使用独立实例和临时目录，仅在 Linux 上读取进程 RSS 数据。测试不应指向生产服务。

## 代码布局

- `internal/catalog` 管理节点规范化、导入、查重、策略校验和各客户端格式生成。仅处理允许的字段。
- `internal/panel` 管理访问、目录、发布、快照和恢复。写操作检查版本号，使用同一个 SQLite 事务更新目录和快照。
- `web/src` 是 Vue 3 界面。管理清单和预览隐藏凭据。编辑单条节点、复制或下载转换结果、客户端实际下载会读取完整参数。
- `deploy` 包含运行时镜像、服务管理与反向代理示例。`scripts` 存放发行及测试工具。

## 构建发行包

在仓库根目录运行 `./scripts/release.sh`。默认输出目录为 `.release`，也可以把空目录路径作为第一个参数传入。设置 `BROWSER_TEST=1` 可同时执行浏览器测试。设置 `DOCKER_IMAGES=1` 后使用 Docker Buildx 生成两种离线镜像。发行工作建议使用独立 Docker 环境，脚本会为两个架构先后使用本地标签 `nodehub:0.1.1`。镜像不会被推送。

修改依赖时更新锁文件和 `THIRD_PARTY_NOTICES.txt`。提交前补充字段校验、数据迁移或回退的测试，核对兼容性说明。不要把未实测的客户端或系统标记为通过。

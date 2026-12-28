#!/bin/sh
# Install from an offline release bundle. Never pull,
# replace an existing deployment or print initialization credentials to logs.
set -eu
cd "$(dirname "$0")"
if command -v sha256sum >/dev/null 2>&1; then
    sha256sum -c SHA256SUMS
elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 -c SHA256SUMS
else
    echo '请先安装 sha256sum 或 shasum。' >&2
    exit 1
fi
command -v docker >/dev/null 2>&1 || { echo '请先安装 Docker 和 Compose 插件。' >&2; exit 1; }
docker compose version
platform=$(docker version --format '{{.Server.Os}}/{{.Server.Arch}}')
case "$platform" in
    linux/amd64) cpu=amd64 ;;
    linux/arm64) cpu=arm64 ;;
    *) echo "不支持当前 Docker 平台 $platform。请使用 Linux AMD64 或 ARM64 容器。" >&2; exit 1 ;;
esac
set -- nodehub-v*-linux-"$cpu".docker.tar.gz
if [ "$#" -ne 1 ] || [ ! -f "$1" ]; then
    echo '缺少对应架构的镜像或目录内存在多个版本，请重新解压到空目录。' >&2
    exit 1
fi
nodehub_compose() { docker compose -f compose.yaml "$@"; }
nodehub_compose config --quiet
existing=$(nodehub_compose ps -a -q)
if [ -n "$existing" ]; then
    echo '已有同名 Compose 项目。为保护原实例，本次未做更改。升级请先参阅 docs/BACKUP.md。' >&2
    exit 1
fi
docker load -i "$1"
nodehub_compose up -d --wait --wait-timeout 90 --no-build --pull never
nodehub_compose exec -T nodehub /nodehub -healthcheck
printf '%s\n' 'NodeHub 已启动，管理入口为服务器本机 http://127.0.0.1:8787/' \
    '首次使用时，在此目录运行以下命令读取一次性初始化密钥。' \
    'docker compose exec nodehub /nodehub -show-setup-key' \
    '远程管理建议使用 SSH 隧道，详见 docs/DEPLOY.md。'

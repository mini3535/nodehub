#!/bin/sh
# Install from an offline release bundle without pulling images or printing credentials.
set -eu
cd "$(dirname "$0")"

nodehub_usage() {
    cat <<'HELP'
用法：sh install.sh [--ip 服务器IPv4 | --domain 域名] [--port 宿主机端口] [--https-port 浏览器端口]
  默认          仅绑定服务器本机 127.0.0.1:8787。
  --ip          绑定全部 IPv4 网卡并显示 HTTP 地址。请先限制防火墙来源。
  --domain      保留本机绑定并启用安全 Cookie。需另行配置 DNS 和 HTTPS 反代。
  --https-port  已有反代的浏览器 HTTPS 端口，默认 443。
  --port        修改宿主机端口，默认 8787。
以上选项用于新安装并写入 .env。已有 .env 时可不带参数运行。
HELP
}
nodehub_fail() { printf '%s\n' "$1" >&2; exit 1; }
nodehub_valid_ip() {
    LC_ALL=C awk -v ip="$1" 'BEGIN {
        if (split(ip, a, /[.]/) != 4) exit 1
        for (i=1; i<=4; i++)
            if (a[i] !~ /^(0|[1-9][0-9]?[0-9]?)$/ || a[i]+0 > 255) exit 1
        if (a[1]+0 == 0 || a[1]+0 == 127 || a[1]+0 >= 224) exit 1
    }'
}
nodehub_valid_domain() {
    LC_ALL=C awk -v host="$1" 'BEGIN {
        n=split(host, a, /[.]/)
        if (length(host)>253 || n<2 || a[n] !~ /^[A-Za-z]/) exit 1
        for (i=1; i<=n; i++)
            if (length(a[i])>63 || a[i] !~ /^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?$/) exit 1
    }'
}
mode=local
host=
port=8787
https_port=443
https_set=false
write_env=false
has_port=false
while [ "$#" -gt 0 ]; do
    case "$1" in
        -h|--help) nodehub_usage; exit 0 ;;
        --ip|--domain)
            [ "$mode" = local ] || nodehub_fail '只能选择一种访问方式。'
            [ "$#" -ge 2 ] || nodehub_fail "$1 缺少地址。"
            case "$1" in
                --ip)
                    case "$2" in ''|*[!0-9.]*) nodehub_fail '请输入服务器可访问的 IPv4 地址。' ;; esac
                    nodehub_valid_ip "$2" || nodehub_fail '请输入服务器可访问的 IPv4 地址。'
                    mode=ip ;;
                --domain)
                    case "$2" in ''|*[!a-zA-Z0-9.-]*) nodehub_fail '请输入裸域名，例如 panel.example.org。' ;; esac
                    nodehub_valid_domain "$2" || nodehub_fail '请输入裸域名，例如 panel.example.org。'
                    mode=domain ;;
            esac
            host=$2
            write_env=true
            shift 2 ;;
        --port|--https-port)
            [ "$#" -ge 2 ] || nodehub_fail "$1 缺少端口号。"
            case "$2" in ''|0*|*[!0-9]*|??????*) nodehub_fail '端口必须为 1 到 65535 的整数。' ;; esac
            [ "$2" -le 65535 ] || nodehub_fail '端口必须为 1 到 65535 的整数。'
            if [ "$1" = --https-port ]; then
                [ "$https_set" = false ] || nodehub_fail '只能指定一个 HTTPS 端口。'
                https_port=$2
                https_set=true
            else
                [ "$has_port" = false ] || nodehub_fail '只能指定一个宿主机端口。'
                port=$2
                has_port=true
            fi
            write_env=true
            shift 2 ;;
        *) nodehub_usage >&2; nodehub_fail "未知选项 $1。" ;;
    esac
done

if [ "$mode" = domain ]; then
    [ "$port" != "$https_port" ] || nodehub_fail '同机反代的 HTTPS 端口和本机端口必须不同。'
    origin="https://$host"
    if [ "$https_port" != 443 ]; then origin="$origin:$https_port"; fi
else
    [ "$https_set" = false ] || nodehub_fail '--https-port 只能配合 --domain 使用。'
    https_port=
fi

if command -v sha256sum >/dev/null 2>&1; then
    sha256sum -c SHA256SUMS
elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 -c SHA256SUMS
else
    nodehub_fail '请先安装 sha256sum 或 shasum。'
fi
command -v docker >/dev/null 2>&1 || nodehub_fail '请先安装 Docker 和 Compose 插件。'
docker compose version
platform=$(docker version --format '{{.Server.Os}}/{{.Server.Arch}}')
case "$platform" in
    linux/amd64) cpu=amd64 ;;
    linux/arm64) cpu=arm64 ;;
    *) nodehub_fail "不支持当前 Docker 平台 $platform。请使用 Linux AMD64 或 ARM64 容器。" ;;
esac
set -- nodehub-v*-linux-"$cpu".docker.tar.gz
if [ "$#" -ne 1 ] || [ ! -f "$1" ]; then
    nodehub_fail '缺少对应架构的镜像或目录内存在多个版本，请重新解压到空目录。'
fi
nodehub_compose() { docker compose -f compose.yaml "$@"; }
config=$(nodehub_compose config)
project=$(printf '%s\n' "$config" | sed -n 's/^name: //p')
[ -n "$project" ] || nodehub_fail '无法确定 Compose 项目名称。请检查 Compose 插件版本。'
existing=$(nodehub_compose ps -a -q)
volumes=$(docker volume ls -q --filter "label=com.docker.compose.project=$project" --filter label=com.docker.compose.volume=nodehub-data)
if [ -n "$existing$volumes" ]; then
    nodehub_fail '已有同名 Compose 项目或数据卷。本次未做更改。请在原目录启动或按 docs/DEPLOY.md 升级。'
fi
if [ "$write_env" = true ]; then
    if [ -e .env ] || [ -L .env ] || [ "${COMPOSE_ENV_FILES+x}" = x ] || [ "${COMPOSE_DISABLE_ENV_FILE:-}" = true ] || [ "${COMPOSE_DISABLE_ENV_FILE:-}" = 1 ]; then
        nodehub_fail '检测到已有 .env 或自定义 Compose 环境文件。请手动配置后不带参数安装。'
    fi
    if [ "${NODEHUB_BIND+x}${NODEHUB_PORT+x}${COOKIE_SECURE+x}" != '' ]; then
        nodehub_fail '请取消已导出的 NODEHUB_BIND、NODEHUB_PORT、COOKIE_SECURE，再使用访问选项。'
    fi
    bind=127.0.0.1
    secure=false
    if [ "$mode" = ip ]; then bind=0.0.0.0; fi
    if [ "$mode" = domain ]; then secure=true; fi
    (umask 077; set -C; printf 'NODEHUB_BIND=%s\nNODEHUB_PORT=%s\nCOOKIE_SECURE=%s\n' "$bind" "$port" "$secure" > .env)
    printf 'NODEHUB_ENTRY=%s\nNODEHUB_HOST=%s\nNODEHUB_HTTPS_PORT=%s\n' "$mode" "$host" "$https_port" >> .env
    nodehub_compose config --quiet
fi
docker load -i "$1"
nodehub_compose up -d --wait --wait-timeout 90 --no-build --pull never
nodehub_compose exec -T nodehub /nodehub -healthcheck
published=$(nodehub_compose port nodehub 8787)
printf 'NodeHub 已启动。服务器端口映射为 %s\n' "$published"
case "$mode" in
    ip)
        printf '从允许的网络在浏览器打开 http://%s:%s/\n' "$host" "$port"
        printf '%s\n' '此地址使用明文 HTTP。请限制端口来源，长期远程管理建议使用 HTTPS。' ;;
    domain)
        printf '请将 %s 解析到服务器，并将 HTTPS 反代指向 127.0.0.1:%s。\n' "$host" "$port"
        printf '待核对地址  %s/（请在反代配置端口 %s）。离线安装器未验证公网入口。\n' "$origin" "$https_port"
        printf '%s\n' '反代示例见 deploy/Caddyfile.panel。' ;;
    local)
        if [ "$write_env" = true ] || { [ ! -e .env ] && [ -z "${COMPOSE_ENV_FILES:-}${COOKIE_SECURE:-}" ] && [ "$published" = "127.0.0.1:$port" ]; }; then
            printf '服务器本机入口 http://127.0.0.1:%s/\n' "$port"
        fi
        printf '%s\n' '从其他设备打开面板，请参阅 docs/DEPLOY.md 中的 IP 和 HTTPS 域名入口。' ;;
esac
printf '%s\n' '首次使用时，在此目录运行以下命令读取一次性初始化密钥。' \
    'docker compose exec nodehub /nodehub -show-setup-key'

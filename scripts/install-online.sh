#!/bin/sh
# Install or upgrade one NodeHub instance on a Linux server with local Docker.
set -eu

version=0.1.3
compose_sha256=551eadf5bcb6ba49ee1c5fd20970fd68ab6e7cde097af114d51d719740e497fc
project=nodehub
mode=
host=
port=8787
funnel_port=443
port_set=false
funnel_port_set=false
ip_confirmed=false
funnel_confirmed=false
work=
locked=false
upgrade=false
existing=false
manifest=compose.yaml
backup=
rollback=false
was_running=false
volume=nodehub_nodehub-data

action_help() {
    cat <<'HELP'
NodeHub 联网安装向导。请在 Linux 服务器上运行。
无参数时在服务器终端选择浏览器入口。也可明确指定一种方式。

  --upgrade              原地升级，默认沿用已有入口，可同时指定新入口和端口
  --domain 域名          使用已有 HTTPS 反代，保留本机绑定
  --ip 服务器IPv4        明文 HTTP，仅供已限制来源的可信网络使用
  --funnel               使用本机已登录的 Tailscale，向公网开放面板
  --local                仅供服务器本机或 SSH 隧道访问
  --port 端口            NodeHub 宿主机端口，默认 8787
  --funnel-port 端口     Tailscale HTTPS 端口，默认 443，也可用 8443 或 10000
  --confirm-ip           确认已限制 HTTP 端口的入站来源
  --confirm-funnel       确认向公网开放面板，仍需 NodeHub 管理员登录
HELP
}
fail() { printf '%s\n' "$*" >&2; exit 1; }
need() { command -v "$1" >/dev/null 2>&1 || fail "请在服务器安装 $1 后重试。"; }
choose_mode() {
    [ -z "$mode" ] || fail '只能指定一种访问方式。'
    mode=$1
}
valid_domain() {
    case "$1" in ''|*[!a-zA-Z0-9.-]*) return 1 ;; esac
    LC_ALL=C awk -v host="$1" 'BEGIN {
        n=split(host, a, /[.]/)
        if (length(host)>253 || n<2 || a[n] !~ /^[A-Za-z]/) exit 1
        for (i=1; i<=n; i++)
            if (length(a[i])>63 || a[i] !~ /^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?$/) exit 1
    }'
}
valid_ipv4() {
    case "$1" in ''|*[!0-9.]*) return 1 ;; esac
    LC_ALL=C awk -v ip="$1" 'BEGIN {
        if (split(ip, a, /[.]/) != 4) exit 1
        for (i=1; i<=4; i++)
            if (a[i] !~ /^(0|[1-9][0-9]?[0-9]?)$/ || a[i]+0 > 255) exit 1
        if (a[1]+0 == 0 || a[1]+0 == 127 || a[1]+0 >= 224) exit 1
    }'
}
valid_port() {
    case "$1" in ''|0*|*[!0-9]*|??????*) return 1 ;; esac
    [ "$1" -le 65535 ]
}
ask() {
    printf '%s' "$1" >&2
    IFS= read -r answer || fail '输入结束，已取消。'
}
confirm() {
    [ -t 0 ] || fail "$1"
    ask '确认继续？输入 yes 继续，或按 Enter 取消。 '
    [ "$answer" = yes ] || fail '已取消。'
}
while [ "$#" -gt 0 ]; do
    case "$1" in
        -h|--help) action_help; exit 0 ;;
        --ip|--domain)
            [ "$#" -ge 2 ] || fail "$1 缺少地址。"
            choose_mode "${1#--}"
            host=$2
            shift ;;
        --local|--funnel) choose_mode "${1#--}" ;;
        --port)
            [ "$#" -ge 2 ] && [ "$port_set" = false ] || fail '--port 需要且只接受一个端口。'
            port=$2
            port_set=true
            shift ;;
        --funnel-port)
            [ "$#" -ge 2 ] && [ "$funnel_port_set" = false ] || fail '--funnel-port 需要且只接受一个端口。'
            funnel_port=$2
            funnel_port_set=true
            shift ;;
        --upgrade) upgrade=true ;;
        --confirm-ip) ip_confirmed=true ;;
        --confirm-funnel) funnel_confirmed=true ;;
        *) fail "未知选项 $1。请使用 --help。" ;;
    esac
    shift
done

[ "$(uname -s)" = Linux ] || fail '请在运行 NodeHub 的 Linux 服务器上执行此向导。'
need docker
need curl
need sha256sum
# Only use the Docker Engine on this server. Ignore custom Compose settings.
[ -z "${DOCKER_HOST:-}" ] || fail '请取消 DOCKER_HOST 并使用服务器本机 Docker context。'
context=$(docker context show) || fail '无法确定 Docker context。'
endpoint=$(docker context inspect --format '{{.Endpoints.docker.Host}}' "$context") || fail '无法读取 Docker context。'
case "$endpoint" in unix:///*) ;; *) fail '当前 Docker context 不使用本机 Unix socket。' ;; esac
nodehub_docker() { docker --context "$context" "$@"; }
platform=$(nodehub_docker version --format '{{.Server.Os}}/{{.Server.Arch}}') || fail '无法连接 Docker Engine。'
case "$platform" in linux/amd64|linux/arm64) ;; *) fail "不支持 Docker 平台 $platform。" ;; esac
engine_version=$(nodehub_docker version --format '{{.Server.Version}}')
engine_major=${engine_version%%.*}
case "$engine_major" in ''|*[!0-9]*) fail '无法识别 Docker Engine 版本。' ;; esac
# Older engines can expose loopback-published ports to adjacent hosts.
[ "$engine_major" -ge 28 ] || fail '请使用 Docker Engine 28 或更高版本。'
nodehub_docker compose version >/dev/null || fail '请安装 Docker Compose 插件。'
[ -z "${COMPOSE_PROJECT_NAME:-}${COMPOSE_FILE:-}" ] || fail '请先取消自定义 COMPOSE_PROJECT_NAME 和 COMPOSE_FILE。'
if [ -n "${NODEHUB_BIND+x}${NODEHUB_PORT+x}${COOKIE_SECURE+x}${PUBLIC_BASE_URL+x}${COMPOSE_ENV_FILES+x}${COMPOSE_DISABLE_ENV_FILE+x}" ]; then
    fail '请先取消已导出的 NodeHub 访问变量和自定义 Compose 环境文件，避免覆盖 .env。'
fi
nodehub_compose() { nodehub_docker compose --env-file .env --project-name "$project" --file "$manifest" "$@"; }

# Only accept unmodified release manifests. Never evaluate a discovered .env.
official_manifest() {
    digest=$(sha256sum "$1") || return 1
    case "${digest%% *}" in
        "$compose_sha256"|\
        7dd3dafe5c7d195050fba134ca7b8e0bc6f68ee4c127a6039ce24965228cc899|\
        9529fe59d145702b87d377bec5064c86660a06456f49eaf7bdbae0a51faca1a9|\
        4c08d7cb6b1d24f039d3a5ebf86e1711cd255f0b118c14dea0c312fa73a665bb|\
        20a6678e9dfc296c3343531b7c48bf7e9a0e1308882b801c4b3a42ae6751ea58|\
        13c9035491185f3d991a69653952fa4eba161d86b419947930821dfdc63f1e39) return 0 ;;
        *) return 1 ;;
    esac
}
inspect_project() {
    containers=$(nodehub_docker ps -aq --no-trunc --filter "label=com.docker.compose.project=$project")
    volumes=$(nodehub_docker volume ls -q --filter "label=com.docker.compose.project=$project")
    named=$(nodehub_docker volume ls --format '{{.Name}}' --filter "name=^$volume$")
    networks=$(nodehub_docker network ls --format '{{.Name}}' --filter "label=com.docker.compose.project=$project")
    users=$(nodehub_docker ps -aq --no-trunc --filter "volume=$volume")
    if [ -n "$networks" ]; then
        [ "$networks" = nodehub_default ] && [ "$(nodehub_docker network inspect -f '{{index .Labels "com.docker.compose.network"}}' nodehub_default)" = default ] ||
            fail '发现已有非标准网络，未修改。'
    fi
    if [ -n "$named$volumes$users$containers" ]; then
        [ "$volumes" = "$volume" ] && [ "$named" = "$volume" ] &&
            [ "$users" = "$containers" ] || fail '发现已有项目，数据卷归属或使用者不一致。未修改。'
        [ "$(nodehub_docker volume inspect -f '{{index .Labels "com.docker.compose.volume"}}' "$volume")" = nodehub-data ] ||
            fail '已有数据卷标签不匹配。未修改。'
    fi
    if [ -n "$containers" ]; then
        case "$containers" in *[!0-9a-f]*) fail '已有多个项目容器，未修改。' ;; esac
        info=$(nodehub_docker inspect -f '{{index .Config.Labels "com.docker.compose.service"}} {{.Config.Image}} {{range .Mounts}}{{.Name}}:{{.Destination}}{{end}}' "$containers")
        printf '%s\n' "$info" | grep -Eq '^nodehub (ghcr.io/mini3535/)?nodehub:(0\.1\.[123]|latest) nodehub_nodehub-data:/data$' ||
            fail '已有容器的服务、镜像或挂载不匹配，未修改。'
    fi
    identity="$containers|$named|$networks"
}
inspect_project
initial=$identity
if [ -n "$containers$named$networks" ]; then existing=true; fi
if [ -n "$containers" ]; then
    original=$(nodehub_docker inspect -f '{{index .Config.Labels "com.docker.compose.project.config_files"}}' "$containers")
    case "$original" in
        /*/compose.yaml|/*/compose.ghcr.yaml|/*/docker-compose.yml|/*/compose.yml|/*/docker-compose.yaml) ;;
        *) fail '已有容器使用非标准清单，请在原部署中升级。' ;;
    esac
    case "$original" in *,*) fail '已有多个 Compose 文件，请在原部署中升级。' ;; esac
    if [ -f "$original" ]; then
        cd -P "${original%/*}" || fail '无法进入原项目目录。'
        manifest=${original##*/}
        original=$PWD/$manifest
        printf '找到已有 NodeHub，原目录为 %s\n' "$PWD"
    fi
    was_running=$(nodehub_docker inspect -f '{{.State.Running}}' "$containers")
fi
check_files() {
    found=false
    for file in compose.yaml compose.yml docker-compose.yml docker-compose.yaml compose.ghcr.yaml compose.override.yaml compose.override.yml docker-compose.override.yaml docker-compose.override.yml; do
        [ -e "$file" ] || [ -L "$file" ] || continue
        [ "$found" = false ] && [ -f "$file" ] && [ ! -L "$file" ] && official_manifest "$file" ||
            fail "已有自定义或多份清单 $file，未覆盖。请按部署指南手动合并。"
        if [ -n "$containers" ] && [ "$PWD/$file" != "$original" ]; then fail '已有容器与当前清单不一致。'; fi
        manifest=$file
        found=true
        existing=true
    done
    if [ -e .env ] || [ -L .env ]; then
        [ "$existing" = true ] && [ -f .env ] && [ ! -L .env ] && LC_ALL=C awk '
            /^[[:space:]]*(#|$)/ {next}
            /^(NODEHUB_BIND|NODEHUB_PORT|COOKIE_SECURE|PUBLIC_BASE_URL)=[^[:space:]$]*$/ {
                split($0,a,"="); if (++seen[a[1]]==1) next
            }
            {exit 1}' .env || fail '已有 .env 含非标准设置或归属不明，请手动合并。'
    fi
}
file_state() {
    for f in "$manifest" .env; do
        if [ -f "$f" ]; then sha256sum "$f" || exit 1; else printf 'missing %s\n' "$f"; fi
    done
}
check_files
snapshot=$(file_state)
if [ "$existing" = true ]; then
    if [ "$upgrade" = false ] && [ -n "$mode" ]; then
        fail '发现已有 NodeHub。请加 --upgrade 原地升级，可同时指定入口和端口。'
    fi
    if [ -z "$mode" ]; then
        [ "$found" = true ] || [ -n "$containers" ] || fail '已有资源但缺少原配置，请指定 --upgrade 和访问方式，例如 --domain panel.example.org --port 8969。'
        mode=keep
    fi
    if [ -n "$containers" ] && [ "$mode" = keep ]; then
        # Respect the published settings even when the original shell supplied them.
        mapping=$(nodehub_docker inspect -f '{{range index .HostConfig.PortBindings "8787/tcp"}}{{.HostIp}}:{{.HostPort}}{{end}}' "$containers")
        live_secure=$(nodehub_docker inspect -f '{{range .Config.Env}}{{if eq (index (split . "=") 0) "COOKIE_SECURE"}}{{.}}{{end}}{{end}}' "$containers")
        if [ "$port_set" = false ]; then port=${mapping##*:}; fi
    elif [ "$port_set" = false ] && [ -f .env ]; then
        saved_port=$(sed -n 's/^NODEHUB_PORT=//p' .env)
        port=${saved_port:-8787}
    fi
    if [ -n "$named" ]; then
        printf '%s\n' '发现已有 NodeHub，将在原项目升级，保留原数据卷。'
    else
        printf '%s\n' '只找到原清单或网络，没有找到原数据卷，将创建新数据卷。' >&2
        [ "$upgrade" = true ] && [ "$mode" != keep ] || fail '请确认原数据位置。要新建数据卷，请同时指定 --upgrade 和访问方式。'
    fi
elif [ "$upgrade" = true ]; then
    fail '没有发现已有 NodeHub，请核对项目名称。首次部署请去掉 --upgrade。'
fi
if [ -z "$mode" ]; then
    [ -t 0 ] || fail '请选择 --domain、--ip、--funnel 或 --local。用 --help 查看用法。'
    printf '%s\n' "NodeHub v$version 服务器安装" \
        '  1. 自有域名，已有 HTTPS 反向代理' \
        '  2. 无自有域名，使用 Tailscale 公网 HTTPS' \
        '  3. 可信网络内通过服务器 IPv4 直连' \
        '  4. 仅服务器本机访问（默认）' >&2
    ask '选择访问方式 [4]。 '
    case "$answer" in
        1) mode=domain; ask '输入域名（例如 panel.example.org）。 '; host=$answer ;;
        2) mode=funnel ;;
        3) mode=ip; ask '输入浏览器能访问的服务器 IPv4。 '; host=$answer ;;
        4|'') mode=local ;;
        *) fail '无效选择，已取消。' ;;
    esac
    if [ "$port_set" = false ]; then
        ask "NodeHub 宿主机端口 [$port]。 "
        port=${answer:-$port}
    fi
    if [ "$mode" = funnel ] && [ "$funnel_port_set" = false ]; then
        ask "Funnel HTTPS 端口 [$funnel_port]，可选 443、8443、10000。 "
        funnel_port=${answer:-$funnel_port}
    fi
fi
valid_port "$port" || fail '端口必须为 1 到 65535 的整数。'
[ "$mode" = funnel ] || { [ "$funnel_port_set" = false ] && [ "$funnel_confirmed" = false ]; } || fail 'Funnel 选项只能用于 --funnel。'
[ "$mode" = ip ] || [ "$ip_confirmed" = false ] || fail '--confirm-ip 只能用于 --ip。'
bind=127.0.0.1
secure=false
origin="http://127.0.0.1:$port"
case "$mode" in
    keep)
        if [ -n "$containers" ]; then
            bind=${mapping%:*}
            secure=${live_secure#COOKIE_SECURE=}
        elif [ -f .env ]; then
            saved_bind=$(sed -n 's/^NODEHUB_BIND=//p' .env)
            bind=${saved_bind:-127.0.0.1}
            secure=$(sed -n 's/^COOKIE_SECURE=//p' .env)
            secure=${secure:-false}
        fi
        case "$bind" in 127.0.0.1|0.0.0.0) ;; *) fail '请明确指定新的访问方式。' ;; esac
        case "$secure" in true|false) ;; *) fail '请核对 COOKIE_SECURE。' ;; esac ;;
    ip)
        valid_ipv4 "$host" || fail '请输入服务器可访问的 IPv4 地址。'
        printf '%s\n' "明文 HTTP 会监听所有 IPv4 网卡。请先在云防火墙或可信网络限制端口 $port 的来源。" >&2
        [ "$ip_confirmed" = true ] || confirm '请先限制网络来源，再传入 --confirm-ip。'
        bind=0.0.0.0
        origin="http://$host:$port" ;;
    domain)
        valid_domain "$host" || fail '请输入裸域名，例如 panel.example.org。'
        secure=true
        origin="https://$host" ;;
    funnel)
        case "$funnel_port" in 443|8443|10000) ;; *) fail 'Funnel HTTPS 端口只可选 443、8443、10000。' ;; esac
        printf '%s\n' 'Funnel 会使用本机的 Tailscale 账号把整个面板开放到公网。任何人都能访问登录页。' >&2
        [ "$funnel_confirmed" = true ] || confirm '请确认同意公开面板，再传入 --confirm-funnel。'
        secure=true ;;
esac

nodehub_tailscale() { timeout --foreground 10 tailscale "$@"; }
nodehub_funnel_unused() {
    funnel_status=$(nodehub_tailscale serve status --json) || fail '无法检查 Tailscale Serve 配置。请确认当前用户有权限操作 Tailscale。'
    if ! printf '%s\n' "$funnel_status" | jq -se --arg p "$funnel_port" '
        def uses_port:
            ((.TCP // {}) | has($p)) or
            any(((.Web // {}), (.AllowFunnel // {})) | keys[]; endswith(":" + $p));
        length == 1 and (.[0] | (type == "null" or type == "object") and
        ([., ((.Foreground // {})[])] | all(uses_port | not)))
    ' >/dev/null; then
        fail "Tailscale HTTPS 端口 $funnel_port 已被占用，或无法确认其配置。请选择空闲端口，现有配置不会被替换。"
    fi
}

if [ "$mode" = funnel ]; then
    command -v tailscale >/dev/null 2>&1 || fail "请先在服务器安装 Tailscale（https://tailscale.com/download/linux）并运行 tailscale up 登录。"
    need timeout
    timeout --foreground 2 true || fail "请安装支持 --foreground 的 GNU coreutils。"
    need jq
    tailscale_status=$(nodehub_tailscale status --json --peers=false) || fail '无法获取 Tailscale 状态。请启动 tailscaled 并在服务器上运行 tailscale up 登录。'
    host=$(printf '%s\n' "$tailscale_status" | jq -er '
        select(.BackendState == "Running") | .Self.DNSName | strings | ascii_downcase | sub("[.]$"; "")
    ') || fail 'Tailscale 尚未连接。请先在服务器上运行 tailscale up 并用自己的账号登录。'
    valid_domain "$host" || fail 'Tailscale 未提供可用的 DNS 名称。请检查 MagicDNS。'
    case "$host" in *.*.ts.net) ;; *) fail 'Tailscale 未提供可用于 Funnel 的 ts.net 域名。' ;; esac
    origin="https://$host"
    [ "$funnel_port" = 443 ] || origin="$origin:$funnel_port"
    nodehub_funnel_unused
fi

umask 077
cleanup() {
    if [ "$rollback" = true ]; then
        set +e
        printf '%s\n' '升级失败，正在还原原配置。' >&2
        restored=true
        for f in "$manifest" .env; do
            if [ -f "$backup/$f" ]; then cp -p "$backup/$f" "$f" || restored=false
            else rm -f "$f" || restored=false
            fi
        done
        if [ "$restored" = false ]; then
            printf '配置恢复失败，请检查备份 %s。\n' "$backup" >&2
        elif [ "$was_running" = true ] && [ -f "$manifest" ]; then
            nodehub_docker compose -p "$project" -f "$manifest" up -d --wait --wait-timeout 90 --no-build --pull never ||
                printf '旧服务恢复失败，请检查 %s 和 docker compose ps。\n' "$backup" >&2
        fi
    fi
    [ -z "$work" ] || rm -rf "$work"
    if [ "$locked" = true ]; then rmdir .nodehub-install.lock; fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
mkdir .nodehub-install.lock 2>/dev/null || fail '当前目录已有安装进程或锁。请确认安装已停止后再处理锁目录。'
locked=true
work=$(mktemp -d ./.nodehub-install.XXXXXXXX)
release_url="https://github.com/mini3535/nodehub/releases/download/v$version"
printf '下载并核对 NodeHub v%s 的 Compose 文件。\n' "$version"
curl -q --fail --silent --show-error --location --proto '=https' --proto-redir '=https' \
    --connect-timeout 10 --max-time 60 --retry 2 -o "$work/compose.yaml" "$release_url/compose.ghcr.yaml"
(cd "$work" && printf '%s  compose.yaml\n' "$compose_sha256" | sha256sum -c - >/dev/null) || fail 'Compose 文件校验失败。未启动容器。'
if [ -f .env ]; then
    awk '!/^(NODEHUB_BIND|NODEHUB_PORT|COOKIE_SECURE)=/' .env > "$work/.env"
else
    echo PUBLIC_BASE_URL= > "$work/.env"
fi
printf 'NODEHUB_BIND=%s\nNODEHUB_PORT=%s\nCOOKIE_SECURE=%s\n' "$bind" "$port" "$secure" >> "$work/.env"
# Pull and validate before touching the active deployment.
(
    cd "$work"
    manifest=compose.yaml
    nodehub_compose config --quiet
    nodehub_compose pull || fail '拉取失败。原服务未变更，请检查 GHCR 连通性后重试。'
)
inspect_project
[ "$identity" = "$initial" ] || fail '部署状态已变化，请重新运行。'
check_files
current=$(file_state)
[ "$current" = "$snapshot" ] || fail '配置已被修改，请重新运行。'
if [ "$existing" = true ]; then
    backup=$(mktemp -d ./.nodehub-backup.XXXXXXXX)
    if [ -f "$manifest" ]; then cp -p "$manifest" "$backup/"; fi
    if [ -f .env ]; then cp -p .env "$backup/"; fi
    printf '配置备份目录 %s/%s\n' "$PWD" "$backup"
    rollback=true
fi
mv "$work/compose.yaml" "$manifest"
mv "$work/.env" .env
if ! nodehub_compose up -d --wait --wait-timeout 90 --no-build --pull never ||
    ! nodehub_compose exec -T nodehub /nodehub -healthcheck; then
    fail 'NodeHub 未通过启动检查。请在项目目录检查 docker compose ps 和 docker compose logs。'
fi
published=$(nodehub_compose port nodehub 8787)
[ "$published" = "$bind:$port" ] || fail "实际端口映射为 $published，与期望的 $bind:$port 不同。没有配置公网入口。"
rollback=false
printf '\nNodeHub 已启动。宿主机端口映射为 %s\n' "$published"
if [ -n "$named" ]; then printf '%s\n' '升级完成。已有管理员请直接使用原密码登录。'; fi
printf '%s\n' '仅在首次初始化时运行以下命令读取一次性密钥，然后在浏览器设置管理员密码。' \
    "  docker compose -p nodehub exec nodehub /nodehub -show-setup-key"

# Require the expected app and a verified certificate. Never follow redirects.
probe() {
    code=$(curl -q --noproxy '*' --proto '=https' --silent --connect-timeout 4 --max-time 7 \
        --output /dev/null --dump-header "$work/headers" --write-out '%{http_code}' "$origin/healthz") || return 1
    [ "$code" = 200 ] && LC_ALL=C awk -v version="$version" '
        { sub(/\r$/, "") }
        tolower($1) == "x-nodehub-version:" && NF == 2 && $2 == version { found=1 }
        END { exit !found }
    ' "$work/headers"
}

case "$mode" in
    keep) printf '%s\n' '继续使用原入口访问。若修改端口，请同步更新反代。' ;;
    ip)
        printf '从允许的网络在浏览器打开 %s/\n' "$origin"
        printf '%s\n' '请在客户端所在网络验证地址，向导不能检查云防火墙的入站规则。' ;;
    domain)
        if probe; then
            printf '服务器已通过 HTTPS 验证，在浏览器打开 %s/\n' "$origin"
        else
            printf '域名入口尚未通过 HTTPS 验证。请将 %s 解析到服务器，HTTPS 反代指向 http://127.0.0.1:%s。\n' "$host" "$port"
            printf 'DNS、证书和反代生效后，在浏览器打开 %s/\n' "$origin"
        fi ;;
    local)
        printf '服务器本机地址 %s/\n' "$origin" ;;
    funnel)
        # Recheck just before editing. The CLI writes with its own ETag check.
        nodehub_funnel_unused
        target="http://127.0.0.1:$port"
        printf '%s\n' '正在请求 Tailscale 开启公网 HTTPS。如需授权，请使用命令显示的 Tailscale 官方页面。'
        if ! timeout --foreground 180 tailscale funnel --bg "--https=$funnel_port" --set-path=/ "$target" >&2; then
            printf '%s\n' 'NodeHub 已启动。Funnel 命令未成功，请检查登录、设备授权和 tailscale funnel status。' >&2
            fail '修复后按部署文档启用入口，无需重新安装 NodeHub。'
        fi
        funnel_status=$(nodehub_tailscale serve status --json) || fail '无法确认已启用的公网入口。请检查 tailscale funnel status。'
        if ! printf '%s\n' "$funnel_status" | jq -e --arg hp "$host:$funnel_port" --arg p "$funnel_port" --arg target "$target" '
            .TCP[$p].HTTPS == true and .AllowFunnel[$hp] == true and .Web[$hp].Handlers["/"].Proxy == $target
        ' >/dev/null; then
            fail '无法确认 Funnel 配置和 NodeHub 地址一致。请检查 tailscale funnel status。'
        fi
        printf '关闭此入口可运行 tailscale funnel --bg --https=%s --set-path=/ off\n' "$funnel_port"
        printf '%s\n' '正在验证公网 HTTPS，等待 DNS 与证书生效。'
        attempts=0
        until probe; do
            attempts=$((attempts + 1))
            if [ "$attempts" -ge 5 ]; then
                printf '公网入口已配置为 %s/，HTTPS 尚未验证。请稍后从外部网络打开。\n' "$origin"
                printf '%s\n' '若仍不能访问，检查 tailscale funnel status、DNS 和设备授权。无需重装 NodeHub。'
                exit 2
            fi
            sleep 3
        done
        printf '服务器已通过 HTTPS 验证，在浏览器打开 %s/\n' "$origin"
        printf '%s\n' '建议再用手机移动网络打开一次，确认外部设备也能访问。' ;;
esac

#!/bin/sh
# Install or upgrade one NodeHub instance on a Linux server with local Docker.
set -eu

version=0.1.10
# The ZIP build changes only the image source. Both editions use this menu.
offline=false
bundle=
compose_sha256=ed3589647921e9867f45527bd52a12baa50d39a6a00dc948a6613d6f878430b8
offline_sha256=0b0aa8e41a7bee5ea4ec5b331e41db2058f56b793e3bb48eeeb508bfdb1bd334
project=nodehub
mode=
host=
port=8787
funnel_port=443
port_set=false
funnel_port_set=false
https_port=443
https_set=false
interactive=false
action=
directory=
instance=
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
NodeHub 服务器管理菜单。请在 Linux 服务器上运行。
用法  sh 脚本名 [项目目录] [选项]
无参数时显示中文菜单，已有实例可以改入口或保留原配置。

  --upgrade              原地升级，默认沿用已有入口，可同时指定新入口和端口
  --domain 域名          使用已有 HTTPS 反代，保留本机绑定
  --https-port 端口      已有反代的浏览器 HTTPS 端口，默认 443
  --status               检查已安装服务和保存的网址，不重新部署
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
    if [ "$answer" = q ] && [ "$interactive" = true ]; then exit 0; fi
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
        --https-port)
            [ "$#" -ge 2 ] && [ "$https_set" = false ] || fail '--https-port 需要且只接受一个端口。'
            https_port=$2
            https_set=true
            shift ;;
        --status) action=s ;;
        /*) [ -z "$directory" ] || fail '只能指定一个安装目录。'; directory=$1 ;;
        --upgrade) upgrade=true ;;
        --confirm-ip) ip_confirmed=true ;;
        --confirm-funnel) funnel_confirmed=true ;;
        *) fail "未知选项 $1。请使用 --help。" ;;
    esac
    shift
done

[ "$(uname -s)" = Linux ] || fail '请在部署 NodeHub 的 Linux 服务器上打开菜单。'
need docker
need curl
need sha256sum
if [ -n "$action" ]; then
    [ -z "$mode" ] && [ "$port_set" = false ] && [ "$https_set" = false ] &&
        [ "$funnel_port_set" = false ] && [ "$upgrade" = false ] &&
        [ "$ip_confirmed" = false ] && [ "$funnel_confirmed" = false ] || fail '--status 不接受部署参数。'
fi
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
        "$compose_sha256"|"$offline_sha256"|\
        c29013e59ff9397fdad7eeba9cb55ecd0ec40502f5b61db9982faca0b02824ae|\
        c3f3a82f01a7bf293c10736f0103b5b059c9b879c07003bf2c64b6c02cf31c03|\
        695fc4aba06051fd1cbc42a5f418093cfff40ce748768bc7195ed42acf38a2f0|\
        0ef25b2d704fb37f219c016968bb24e43da31eee913231de3d7de07339595dfd|\
        176c2e281a9db5fbf042921b1f79311030bf4326c9cbd15be01754c8397f599c|\
        4622f7cecf1b0ca48779954a14b4de5dce54a0ed2659b22aa7fa8373a9437d5c|\
        e1959c0415599ca0dc2e5cd760aa4092c74bb009f07b716991c4ba1d639aafeb|\
        abf5a7518c8449bed562b000f70f6b30d371c0d1bdfdaafdffb9e3a9ab1918e7|\
        929d0a177204b9afd02f342210175f921918a00cac76a34c77f90cc36a56fcfd|\
        5b076f405612ba8f36d389fa74783e00d21ba29bf9226e823ed585fec07ce8de|\
        67584fead27ca26333406f58190e31604ad1933e9481a39b8f6ac60379ef0de5|\
        e81a5f04f824544af0a2c5d62a2cf4fe3f70e88f565fca54643de327309c38cd|\
        551eadf5bcb6ba49ee1c5fd20970fd68ab6e7cde097af114d51d719740e497fc|\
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
        # Accept released patch versions in this minor line, including this build.
        # Derive the upper bound from the menu version on every upgrade/status check.
        printf '%s\n' "$info" | awk -v current="$version" '
            NR == 1 && /^nodehub (ghcr[.]io\/mini3535\/)?nodehub:([0-9]+[.][0-9]+[.][1-9][0-9]*|latest) nodehub_nodehub-data:\/data$/ {
                sub(/^.*:/, "", $2)
                split(current, c, /[.]/)
                split($2, v, /[.]/)
                ok = ($2 == "latest" || ("v" v[1] "." v[2] == "v" c[1] "." c[2] && v[3] + 0 <= c[3] + 0))
            }
            END { exit !(NR == 1 && ok) }' ||
            fail '已有容器的服务、镜像或挂载不匹配，未修改。'
    fi
    identity="$containers|$named|$networks"
}
# Resolve old launcher links and the package path before switching projects.
launcher=$(readlink -f "$0") || fail '无法定位安装脚本。'
if [ "$offline" = true ]; then
    bundle=${launcher%/*}
fi
if [ -z "$directory" ] && { [ "$offline" = true ] || [ "$launcher" = "${HOME:-}/nodehub.sh" ]; }; then
    [ -n "${HOME:-}" ] || fail '请指定项目目录的绝对路径。'
    directory=$HOME/nodehub
fi
if [ -n "$directory" ]; then
    if [ ! -d "$directory" ]; then
        [ -z "$action" ] || fail '项目目录不存在。'
        (umask 077; mkdir -p "$directory")
    fi
    cd -P "$directory" || fail '无法进入项目目录。'
fi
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
            /^(NODEHUB_BIND|NODEHUB_PORT|COOKIE_SECURE|PUBLIC_BASE_URL|NODEHUB_ENTRY|NODEHUB_HOST|NODEHUB_HTTPS_PORT)=[^[:space:]$]*$/ {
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
# Only inspect this server's TCP listeners and Docker-published ports. Docker
# may publish through firewall rules with no process listening on the host.
read_ports() {
    if command -v ss >/dev/null 2>&1 && listeners=$(ss -H -lnt 2>/dev/null); then
        host_ports=$(printf '%s\n' "$listeners" | awk '{n=split($4,a,":"); print a[n]}')
    elif [ -r /proc/net/tcp ]; then
        set -- /proc/net/tcp
        if [ -r /proc/net/tcp6 ]; then set -- "$@" /proc/net/tcp6; fi
        host_ports=$(LC_ALL=C awk '$4=="0A" {
            split($2,a,":"); port=0
            for (i=1;i<=4;i++) port=port*16+index("0123456789ABCDEF",toupper(substr(a[2],i,1)))-1
            print port
        }' "$@")
    else
        host_ports=
        printf '%s\n' '未能读取系统监听端口，将由 Docker 最终检查。' >&2
    fi
    published_ports=$(nodehub_docker ps --no-trunc --format '{{.ID}} {{.Ports}}') || fail '无法读取 Docker 端口。'
}
port_taken() {
    # Ignore our own mapping when preserving it or changing the bind address.
    if [ "$was_running" != true ] || [ "$1" != "$current_port" ]; then
        if printf '%s\n' "$host_ports" | grep -Fxq "$1"; then return 0; fi
    fi
    printf '%s\n' "$published_ports" | LC_ALL=C awk -v p="$1" -v own="$containers" '
        $1 != own {
            n=split($0,parts,/, */)
            for (i=1;i<=n;i++) {
                if (parts[i] !~ /->[0-9-]+\/tcp$/) continue
                sub(/->.*/,"",parts[i]); sub(/^.*:/,"",parts[i]); split(parts[i],a,"-")
                if (a[1]+0==p || (a[2]!="" && a[1]+0<p && p<a[2]+0)) found=1
            }
        } END {exit !found}'
}
check_port() {
    valid_port "$port" || { printf '%s\n' '端口必须为 1 到 65535 的整数。' >&2; return 1; }
    if { [ "$mode" = domain ] && [ "$port" = "$https_port" ]; } ||
        { [ "$mode" = keep ] && [ "$previous_mode" = domain ] && [ "$port" = "$previous_https" ]; }; then
        printf '%s\n' '同机反代的 HTTPS 端口和 NodeHub 本机端口必须不同。' >&2
        return 1
    fi
    if port_taken "$port"; then
        printf '端口 %s 已被占用。保留原服务，请换一个端口。\n' "$port" >&2
        return 1
    fi
}
choose_port() {
    if [ "$port_set" = true ] || [ "$interactive" = false ] || [ "$mode" = keep ]; then
        check_port || fail '可用 --port 指定其他端口，或重新打开菜单。'
        return
    fi
    suggested=$port
    if ! valid_port "$suggested" || port_taken "$suggested" || { [ "$mode" = domain ] && [ "$suggested" = "$https_port" ]; }; then
        suggested=8787
        while port_taken "$suggested" || { [ "$mode" = domain ] && [ "$suggested" = "$https_port" ]; }; do
            suggested=$((suggested+1))
            if [ "$suggested" -gt 8887 ]; then suggested=; break; fi
        done
    fi
    case "$mode" in
        ip) label='浏览器直连端口（例如 8969）' ;;
        domain) label='NodeHub 本机端口，供反代连接' ;;
        *) label='NodeHub 本机端口' ;;
    esac
    while :; do
        ask "$label [$suggested]，输入 q 取消。 "
        port=${answer:-$suggested}
        if check_port; then return; fi
    done
}
https_origin() {
    origin="https://$host"
    if [ "$1" != 443 ]; then origin="$origin:$1"; fi
}
# Metadata identifies the browser entry, not the subscription base URL. Older
# installations have no metadata. Never infer a remote host from a bind IP.
setting() {
    if [ -f .env ]; then sed -n "s/^$1=//p" .env; fi
}
load_entry() {
    previous_mode=$(setting NODEHUB_ENTRY)
    previous_host=$(setting NODEHUB_HOST)
    previous_https=$(setting NODEHUB_HTTPS_PORT)
    previous_port=$(setting NODEHUB_PORT)
    previous_port=${previous_port:-8787}
    previous_bind=$(setting NODEHUB_BIND)
    previous_bind=${previous_bind:-127.0.0.1}
    previous_secure=$(setting COOKIE_SECURE)
    previous_secure=${previous_secure:-false}
    current_port=
    if [ -n "$containers" ]; then
        mapping=$(nodehub_docker inspect -f '{{range index .HostConfig.PortBindings "8787/tcp"}}{{.HostIp}}:{{.HostPort}}{{end}}' "$containers")
        live_secure=$(nodehub_docker inspect -f '{{range .Config.Env}}{{if eq (index (split . "=") 0) "COOKIE_SECURE"}}{{.}}{{end}}{{end}}' "$containers")
        current_port=${mapping##*:}
        previous_port=$current_port
        previous_bind=${mapping%:*}
        previous_secure=${live_secure#COOKIE_SECURE=}
    fi
    valid_port "$previous_port" || fail '无法识别原服务的端口，请核对项目配置。'
    case "$previous_bind" in 127.0.0.1|0.0.0.0) ;; *) fail '请核对原项目的监听地址。' ;; esac
    case "$previous_secure" in true|false) ;; *) fail '请核对 COOKIE_SECURE。' ;; esac
    case "$previous_mode:$previous_bind:$previous_secure" in
        domain:127.0.0.1:true|funnel:127.0.0.1:true)
            valid_domain "$previous_host" && valid_port "$previous_https" || fail '请核对保存的 HTTPS 入口。'
            if [ "$previous_mode" = funnel ]; then
                case "$previous_host:$previous_https" in *.*.ts.net:443|*.*.ts.net:8443|*.*.ts.net:10000) ;; *) fail '请核对原 Funnel 入口。' ;; esac
            fi ;;
        ip:0.0.0.0:false) valid_ipv4 "$previous_host" || fail '请核对保存的 IP 地址。' ;;
        *:127.0.0.1:false) previous_mode=local; previous_host=; previous_https= ;;
        *) previous_mode=unknown; previous_host=; previous_https= ;;
    esac
    if [ "$port_set" = false ]; then port=$previous_port; fi
}
previous_origin() {
    host=$previous_host
    case "$previous_mode" in
        domain|funnel) https_origin "$previous_https" ;;
        ip) origin="http://$host:$port" ;;
        local) origin="http://127.0.0.1:$port" ;;
        *) origin= ;;
    esac
}
show_existing() {
    printf '当前映射  %s:%s → 容器 8787\n' "$previous_bind" "$previous_port"
    case "$previous_mode" in
        unknown) printf '%s\n' '尚未保存管理网址，选 1、2 或 3 设置浏览器入口。' ;;
        *)
            (port=$previous_port; previous_origin; printf '上次配置  %s/\n' "$origin") ;;
    esac
}
access_menu() {
    interactive=true
    printf '\nNodeHub v%s · 服务器安装与升级\n' "$version" >&2
    if [ "$offline" = true ]; then printf '%s\n' '使用离线包内的镜像。' >&2; fi
    if [ "$existing" = true ]; then show_existing >&2; fi
    for common_port in 80 443; do
        if port_taken "$common_port"; then printf '端口 %s 已被占用，原服务不受影响。\n' "$common_port" >&2; fi
    done
    printf '%s\n' '' '选择浏览器访问方式' \
        '  1. 使用已有 HTTPS 反代 · 域名和浏览器端口' \
        '  2. 免自有域名 HTTPS · Tailscale Funnel，需账号授权' \
        '  3. IP + 自选端口 · HTTP 直连，仅限可信网络' >&2
    default=q
    if [ -n "$named" ] && { [ "$found" = true ] || [ -n "$containers" ]; }; then
        default=0
        printf '%s\n' '' '管理已有服务' '  0. 保持原入口和端口，直接升级' >&2
    fi
    if [ -n "$containers" ]; then
        printf '%s\n' '  s. 网址与状态    l. 最近日志    k. 读取首次初始化密钥' \
            '  b. 启动          r. 重启        t. 停止' >&2
    fi
    if [ "$launcher" = "${HOME:-}/nodehub.sh" ] && [ -n "$containers" ]; then
        printf '%s\n' '  n. 添加菜单快捷命令（优先 nh，已占用则用 nhub）' >&2
    fi
    printf '%s\n' '  q. 退出' >&2
    while :; do
        ask "选择访问方式或管理操作 [$default]。 "
        case "${answer:-$default}" in
            0) [ "$default" = 0 ] || continue; mode=keep ;;
            1) mode=domain ;;
            2) mode=funnel ;;
            3) mode=ip ;;
            s|l|k|b|r|t) [ -n "$containers" ] || continue; action=$answer ;;
            n) [ "$launcher" = "${HOME:-}/nodehub.sh" ] && [ -n "$containers" ] || continue; action=n ;;
            q) exit 0 ;;
            *) printf '%s\n' '请选择菜单中列出的选项。' >&2; continue ;;
        esac
        break
    done
    if [ "$mode" = domain ]; then
        printf '%s\n' '此方式要求已有反代和 DNS。若只想用服务器 IP 加端口，请选 3。' >&2
        while :; do
            ask '反代的域名（如 panel.example.org）。 '
            host=$answer
            if valid_domain "$host"; then break; fi
            printf '%s\n' '只填域名，下一步填写端口。' >&2
        done
        if [ "$https_set" = false ]; then
            if [ "$previous_mode" = domain ]; then https_port=$previous_https; fi
            while :; do
                ask "反代已配置的浏览器 HTTPS 端口 [$https_port]，例如 8443。 "
                if valid_port "${answer:-$https_port}"; then https_port=${answer:-$https_port}; break; fi
                printf '%s\n' '端口必须为 1 到 65535 的整数。' >&2
            done
        fi
    elif [ "$mode" = ip ]; then
        suggested_ip=
        if [ "$previous_mode" = ip ]; then suggested_ip=$previous_host; fi
        while :; do
            ask "电脑能访问的服务器 IPv4${suggested_ip:+ [$suggested_ip]}。 "
            host=${answer:-$suggested_ip}
            if valid_ipv4 "$host"; then break; fi
            printf '%s\n' '请填服务器 IPv4 地址，端口下一步再选。' >&2
        done
    elif [ "$mode" = funnel ] && [ "$funnel_port_set" = false ]; then
        if [ "$previous_mode" = funnel ]; then funnel_port=$previous_https; fi
        while :; do
            ask "Funnel HTTPS 端口 [$funnel_port]，可选 443、8443、10000。 "
            case "${answer:-$funnel_port}" in
                443|8443|10000) funnel_port=${answer:-$funnel_port}; break ;;
                *) printf '%s\n' 'Funnel 端口只可选 443、8443 或 10000。' >&2 ;;
            esac
        done
    fi
}

# A parking page can return HTTP 200 for every path. Require both the
# application's health marker and its actual login page on the same origin.
probe() {
    probe_error='无法连接或证书校验失败'
    code=$(curl -q --noproxy '*' --proto "=${1%%:*}" --silent --connect-timeout 4 --max-time 7 \
        --max-filesize 65536 --output /dev/null --dump-header "$work/headers" --write-out '%{http_code}' "$1/healthz") || return 1
    probe_error="健康检查返回 HTTP $code，未确认是 NodeHub"
    [ "$code" = 200 ] || return 1
    probe_error='网站可达，但未返回 NodeHub 的版本标记，可能是占位页或其他网站'
    LC_ALL=C awk -v version="$version" '
        { sub(/\r$/, "") }
        tolower($1) == "x-nodehub-version:" && NF == 2 && $2 == version { found=1 }
        END { exit !found }
    ' "$work/headers" || return 1
    marker=$(LC_ALL=C awk '{sub(/\r$/, "")} tolower($1)=="x-nodehub-instance:" && NF==2 {print $2}' "$work/headers")
    if [ "$1" = "http://127.0.0.1:$port" ]; then
        case "$version" in
            0.1.1|0.1.2|0.1.3) : ;;
            *) printf '%s\n' "$marker" | grep -Eq '^[0-9a-f]{32}$' || return 1 ;;
        esac
        instance=$marker
    else
        probe_error='域名与服务器本机的 NodeHub 实例标记不匹配，请检查反代目标'
        [ -n "$instance" ] && [ "$marker" = "$instance" ] || return 1
    fi
    probe_error='首页未返回 NodeHub 登录页面，请核对反代的根路径'
    code=$(curl -q --noproxy '*' --proto "=${1%%:*}" --silent --connect-timeout 4 --max-time 7 \
        --max-filesize 262144 --output "$work/index" --write-out '%{http_code}' "$1/") || return 1
    [ "$code" = 200 ] && grep -Fq '<title>NodeHub' "$work/index"
}
report_entry() {
    case "$1" in
        ip)
            printf '\n管理面板  %s/\n' "$origin"
            printf '本机端口已验证。请在可信网络打开，确认安全组仅允许你的来源访问 TCP %s。\n' "$port" ;;
        domain|funnel)
            if probe "$origin"; then
                printf '服务器已通过 HTTPS 验证，在浏览器打开 %s/\n' "$origin"
                printf '%s\n' '请再从外部网络确认可达。'
            else
                printf '\n入口尚未通过 HTTPS 验证。%s。\n' "$probe_error" >&2
                printf '待核对地址  %s/\n请勿在未确认的网站输入密码或初始化密钥。\n' "$origin" >&2
                if [ "$1" = domain ]; then
                    printf '请将 %s 解析到服务器，核对 HTTPS 证书和反代端口 %s。\n' "$host" "$https_port" >&2
                    printf '同机反代上游  http://127.0.0.1:%s  保留原始 Host 和端口。\n' "$port" >&2
                    printf '%s\n' '没有反代时，可重新打开菜单，选 2 使用 Funnel，或选 3 在可信网络直连。' >&2
                else
                    printf '%s\n' '请检查 tailscale funnel status、DNS 和设备授权。' >&2
                fi
                return 2
            fi ;;
        local) printf '仅服务器本机可打开 %s/\n' "$origin" ;;
        *) printf '%s\n' '尚未保存管理网址，选 1、2 或 3 设置浏览器入口。' ;;
    esac
}
# Retire only exact official copies from prior installations. Do this only
# after the replacement is healthy. Never follow or replace a custom link.
retire_installer() {
    old=$1
    [ -f "$old" ] && [ ! -L "$old" ] && [ -f "$launcher" ] || return 0
    digest=$(sha256sum "$old") || return 1
    case "$old:${digest%% *}" in
        install-online.sh:1e7ef6f7546952f7baf701a585e600c5b0bc5ab9f79196aca5388f9aa6beb689|\
        install.sh:64071350e661cb176015f3c0519ae0740b8a41057dc4c55f33a58a506f3bf794|\
        install-online.sh:2e301ed6047dc6fe0331637b6cca744beb7e5c91502f1e66ec0a91b5bb072bcc|\
        install-online.sh:4939765f079dd6597984f1d27bf95f8269d56f1875a5f1d474fa0fa7579a9639|\
        install-online.sh:079e893e99cedc4bb464e682ea6e4038ad273cae0ef11b00c1be1e2dd4298359|\
        install-online.sh:cd42db767f7b54eddc9c2ca26cd31cf73396f5847e10ece6e3a03a808994b472|\
        install-online.sh:f627bc1250ea4587398c46aed372738400a9003bca85a8cf136c7c697102ce3e|\
        install-online.sh:e8946227dc52a27ea03f4578e6c708107dac7356df59b9a01d6f757726f875b8|\
        install-online.sh:9c58b7709fd04a4b637fa5c567f426eee28eab8b895ac37b6c822edb60fe83ba|\
        install.sh:49efc0cc51fcf979b033a8dcfe7a23fa4276525c33204dfc5d3a3d7c441f3d2e|\
        install.sh:2569700b5b2544b2b14935909fc44429d86fdc71cf31ac0ec146f02a8dd0f4d9|\
        install.sh:7ca61f7a5c7504a574290ade66fe8783ff08ad8bc8e657616ce572605134f604|\
        install.sh:12d39829920da257d1500fc493a5e51f9635c030fa2bddab4a9fc19297ed1be0|\
        install.sh:8fd80a8cb6abab8b400c65859cf30068c856149abe42c75d4dcd2fa9ba6aee1d|\
        install.sh:9fd21d3bb604441ff43ac98ca00b4babdbfb8d105dc2d89c6bdf0694d47ce0eb|\
        install.sh:d78741fdc0cee47d75a9bd0a9df21dd7790b0f9a3439d133219cc28d3a8ec49e) ;;
        *) return 0 ;;
    esac
    cp -p "$old" "$backup/$old" && ln -s "$launcher" "$work/$old" &&
        [ ! -L "$old" ] && [ "$(sha256sum "$old")" = "$digest" ] &&
        mv -f "$work/$old" "$old" || return 1
    printf '已将 %s 切换到新菜单，原脚本已备份。\n' "$old"
}
# Install a launcher only on explicit request. Never replace an existing command.
shortcut() {
    if [ "$(id -u)" = 0 ]; then bin_dir=/usr/local/bin; else bin_dir=$HOME/.local/bin; fi
    case ":$PATH:" in
        *":$bin_dir:"*) ;;
        *) fail '命令目录不在 PATH 中，请继续用 sh ~/nodehub.sh。' ;;
    esac
    [ -d "$bin_dir" ] && [ -w "$bin_dir" ] || fail '快捷命令目录不可写，请继续用 sh ~/nodehub.sh。'
    for name in nh nhub; do
        target=$bin_dir/$name
        if [ -e "$target" ] || [ -L "$target" ] || command -v "$name" >/dev/null 2>&1; then continue; fi
        temp=$(mktemp "$bin_dir/.nodehub-launch.XXXXXX") || fail '无法创建快捷命令。'
        trap 'rm -f "$temp"' EXIT
        printf '%s\n' '#!/bin/sh' 'exec sh "$HOME/nodehub.sh" "$@"' > "$temp"
        chmod 700 "$temp"
        ln -T "$temp" "$target" || fail '快捷命令已被占用，未覆盖。'
        printf '下次在服务器输入 %s 即可打开菜单。请保留 ~/nodehub.sh。\n' "$name"
        return
    done
    fail 'nh 和 nhub 都已被占用，未覆盖。请继续用 sh ~/nodehub.sh。'
}
manage() {
    [ -n "$containers" ] || fail '未找到已安装的 NodeHub 容器。'
    case "$action" in
        n) shortcut; exit 0 ;;
        l) nodehub_docker logs --tail 50 "$containers"; exit 0 ;;
        k)
            [ -t 0 ] && [ -t 1 ] || fail '仅可在交互终端查看，请勿分享密钥。'
            printf '%s\n' '仅首次初始化需要，切勿截图或分享。' >&2
            nodehub_docker exec "$containers" /nodehub -show-setup-key
            exit 0 ;;
        b) nodehub_docker start "$containers" >/dev/null; printf '%s\n' '已启动，请稍后按 s 检查状态。'; exit 0 ;;
        r) nodehub_docker restart "$containers" >/dev/null; printf '%s\n' '已重启，请稍后按 s 检查状态。'; exit 0 ;;
        t) printf '%s\n' '停止后管理页和设备订阅将暂时不可用，数据卷保留。' >&2
           confirm '请在服务器交互终端确认停止。'
           nodehub_docker stop "$containers" >/dev/null; printf '%s\n' '已停止。'; exit 0 ;;
    esac
    show_existing
    [ "$was_running" = true ] || fail '容器已停止。在菜单中选 b 启动。'
    nodehub_docker exec "$containers" /nodehub -healthcheck || fail '容器健康检查失败，请查看日志。'
    version=$(nodehub_docker exec "$containers" /nodehub -version | awk 'NR==1 && $1=="NodeHub" {print $2}')
    [ -n "$version" ] || fail '无法读取运行版本。'
    previous_origin
    https_port=$previous_https
    work=$(mktemp -d)
    trap 'rm -rf "$work"' EXIT
    probe "http://127.0.0.1:$port" || fail "本机端口检查失败。$probe_error。"
    printf 'NodeHub v%s 正在运行。\n' "$version"
    report_entry "$previous_mode"
    exit 0
}
load_entry
if [ "$existing" = true ]; then
    if [ "$upgrade" = false ] && [ -n "$mode" ]; then
        fail '发现已有 NodeHub。请加 --upgrade 原地升级，可同时指定入口和端口。'
    fi
elif [ "$upgrade" = true ]; then
    fail '没有发现已有 NodeHub，请核对项目名称。首次部署请去掉 --upgrade。'
fi
if [ -n "$action" ]; then manage; fi
read_ports
if [ -z "$mode" ] && [ "$upgrade" = false ] && [ -t 0 ]; then
    access_menu
    if [ -n "$action" ]; then manage; fi
elif [ -z "$mode" ] && [ "$upgrade" = true ]; then
    [ "$found" = true ] || [ -n "$containers" ] || fail '已有资源但缺少原配置，请指定 --upgrade 和访问方式。'
    mode=keep
fi
[ -n "$mode" ] || fail '请在交互终端打开菜单。非交互安装请指定访问方式，升级请传入 --upgrade。'
if [ "$existing" = true ]; then
    if [ -n "$named" ]; then
        printf '%s\n' '发现已有 NodeHub，将在原项目升级，保留原数据卷。'
    else
        printf '%s\n' '只找到原清单或网络，没有找到原数据卷。继续会新建空数据卷。' >&2
        if [ "$interactive" = true ]; then confirm '请确认原数据位置。'
        else [ "$upgrade" = true ] && [ "$mode" != keep ] || fail '请确认原数据位置。要新建数据卷，请同时指定 --upgrade 和访问方式。'
        fi
    fi
fi
[ "$mode" = domain ] || [ "$https_set" = false ] || fail '--https-port 只能配合 --domain 使用。'
valid_port "$https_port" || fail '浏览器 HTTPS 端口必须为 1 到 65535 的整数。'
choose_port
if [ "$previous_mode" = funnel ] && { [ "$port" != "$previous_port" ] || { [ "$mode" != keep ] && [ "$mode" != funnel ]; } || { [ "$mode" = funnel ] && [ "$funnel_port" != "$previous_https" ]; }; }; then
    # Changing the target while the old Funnel is live could expose a different service.
    need jq
    need timeout
    need tailscale
    old_status=$(timeout --foreground 10 tailscale serve status --json) || fail '无法确认旧 Funnel 状态。'
    if ! printf '%s\n' "$old_status" | jq -se --arg hp "$previous_host:$previous_https" --arg target "http://127.0.0.1:$previous_port" '
        length == 1 and (.[0] | (type=="object" or type=="null") and (.Web[$hp].Handlers["/"].Proxy != $target))' >/dev/null; then
        fail "请先在服务器核对并关闭原公网入口，避免继续转发到旧端口。命令为 tailscale funnel --bg --https=$previous_https --set-path=/ off"
    fi
fi

[ "$mode" = funnel ] || { [ "$funnel_port_set" = false ] && [ "$funnel_confirmed" = false ]; } || fail 'Funnel 选项只能用于 --funnel。'
[ "$mode" = ip ] || [ "$ip_confirmed" = false ] || fail '--confirm-ip 只能用于 --ip。'
bind=127.0.0.1
secure=false
origin="http://127.0.0.1:$port"
case "$mode" in
    keep)
        bind=$previous_bind
        secure=$previous_secure
        https_port=$previous_https
        previous_origin ;;
    ip)
        valid_ipv4 "$host" || fail '请输入服务器可访问的 IPv4 地址。'
        printf '%s\n' "明文 HTTP 会监听所有 IPv4 网卡。请先在云防火墙或可信网络限制端口 $port 的来源。" >&2
        [ "$ip_confirmed" = true ] || confirm '请先限制网络来源，再传入 --confirm-ip。'
        bind=0.0.0.0
        origin="http://$host:$port" ;;
    domain)
        valid_domain "$host" || fail '请输入裸域名，例如 panel.example.org。'
        secure=true
        https_origin "$https_port" ;;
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
    https_port=$funnel_port
    https_origin "$https_port"
    if [ "$previous_mode" = funnel ] && [ "$previous_host" = "$host" ] && [ "$previous_port" = "$port" ] && [ "$previous_https" = "$funnel_port" ] &&
        funnel_status=$(nodehub_tailscale serve status --json) &&
        printf '%s\n' "$funnel_status" | jq -e --arg hp "$host:$funnel_port" --arg p "$funnel_port" --arg target "http://127.0.0.1:$port" '
            .TCP[$p].HTTPS == true and .AllowFunnel[$hp] == true and .Web[$hp].Handlers["/"].Proxy == $target
        ' >/dev/null; then
        mode=keep
    else
        nodehub_funnel_unused
    fi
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
if [ "$offline" = true ]; then
    image="nodehub-v$version-linux-${platform#linux/}.docker.tar.gz"
    printf '正在校验离线包并准备 %s 镜像。\n' "$platform"
    [ -f "$bundle/$image" ] && [ -f "$bundle/compose.yaml" ] && [ -f "$bundle/SHA256SUMS" ] || fail '离线包不完整，请重新解压官方 ZIP。'
    (cd "$bundle" && awk -v file="$image" '$2==file {n++} END {exit n!=1}' SHA256SUMS &&
        sha256sum -c SHA256SUMS >/dev/null) || fail '离线包校验失败。原服务未变更。'
    cp "$bundle/compose.yaml" "$work/compose.yaml"
    expected=$offline_sha256
else
    release_url="https://github.com/mini3535/nodehub/releases/download/v$version"
    printf '下载并核对 NodeHub v%s 的 Compose 文件。\n' "$version"
    curl -q --fail --silent --show-error --location --proto '=https' --proto-redir '=https' \
        --connect-timeout 10 --max-time 60 --retry 2 -o "$work/compose.yaml" "$release_url/compose.ghcr.yaml"
    expected=$compose_sha256
fi
(cd "$work" && printf '%s  compose.yaml\n' "$expected" | sha256sum -c - >/dev/null) || fail 'Compose 文件校验失败。未启动容器。'
if [ -f .env ]; then
    awk '!/^(NODEHUB_BIND|NODEHUB_PORT|COOKIE_SECURE|NODEHUB_ENTRY|NODEHUB_HOST|NODEHUB_HTTPS_PORT)=/' .env > "$work/.env"
else
    echo PUBLIC_BASE_URL= > "$work/.env"
fi
printf 'NODEHUB_BIND=%s\nNODEHUB_PORT=%s\nCOOKIE_SECURE=%s\n' "$bind" "$port" "$secure" >> "$work/.env"
entry=$mode
if [ "$entry" = keep ]; then entry=$previous_mode; fi
case "$entry" in
    ip|local) https_port= ;;
    unknown) host=; https_port= ;;
esac
printf 'NODEHUB_ENTRY=%s\nNODEHUB_HOST=%s\nNODEHUB_HTTPS_PORT=%s\n' "$entry" "$host" "$https_port" >> "$work/.env"
# Validate configuration and stage the image before changing live files.
(
    cd "$work"
    manifest=compose.yaml
    nodehub_compose config --quiet
    if [ "$offline" = true ]; then
        nodehub_docker load -i "$bundle/$image" || fail '本地镜像载入失败。原服务未变更。'
        [ "$(nodehub_docker image inspect --format '{{.Os}}/{{.Architecture}}' "nodehub:$version")" = "$platform" ] || fail '离线镜像与服务器架构不符。'
    else
        nodehub_compose pull || fail '拉取失败。原服务未变更，请检查 GHCR 连通性后重试。'
    fi
)
inspect_project
[ "$identity" = "$initial" ] || fail '部署状态已变化，请重新运行。'
check_files
read_ports
check_port || fail '端口占用情况已变化，请重新选择。'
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
probe "http://127.0.0.1:$port" || fail "服务器本机端口 $port 验证失败。$probe_error。"
rollback=false
printf '\nNodeHub 已启动。宿主机端口映射为 %s\n' "$published"
if [ -n "$backup" ] && { [ "$launcher" = "${HOME:-}/nodehub.sh" ] || [ "$offline" = true ]; }; then
    for old_file in install-online.sh install.sh; do
        retire_installer "$old_file" || printf '未能切换 %s，请使用 %s。\n' "$old_file" "$launcher" >&2
    done
fi
if [ -n "$named" ]; then printf '%s\n' '升级完成。已有管理员请直接使用原密码登录。'; fi
printf '项目目录  %s\n' "$PWD"
if [ "$launcher" = "${HOME:-}/nodehub.sh" ]; then
    printf '%s\n' '下次运行 sh ~/nodehub.sh 可查看网址或更改端口。选 n 可添加快捷命令。关闭终端后服务继续运行。'
elif [ "$offline" = true ]; then
    printf '请保留离线包目录。下次用 sh "%s" 打开管理菜单。关闭终端后服务继续运行。\n' "$launcher"
else
    printf '%s\n' '下次可重新运行此脚本查看网址或更改端口。关闭终端后服务继续运行。'
fi
if [ -n "$named" ] && [ "$mode" != keep ] && { [ "$entry" != "$previous_mode" ] || [ "$previous_port" != "$port" ] || [ "$host" != "$previous_host" ] || [ "$previous_https" != "$https_port" ]; }; then
    printf '%s\n' '若订阅也使用旧入口，请同步更新客户端中的域名或端口，保留原订阅路径。'
fi
if [ "$mode" != funnel ]; then
    report_entry "$entry"
else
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
    until probe "$origin"; do
        attempts=$((attempts + 1))
        if [ "$attempts" -ge 5 ]; then
            printf '公网入口已配置为 %s/，HTTPS 尚未验证。请稍后从外部网络打开。\n' "$origin"
            printf '%s\n' '若仍不能访问，检查 tailscale funnel status、DNS 和设备授权。无需重装 NodeHub。'
            exit 2
        fi
        sleep 3
    done
    printf '服务器已通过 HTTPS 验证，在浏览器打开 %s/\n' "$origin"
    printf '%s\n' '请再从外部网络确认可达。'
fi
printf '%s\n' '首次设置请在服务器查看一次性密钥，切勿分享。已有管理员直接用原密码登录。' \
    '  在菜单中选 k，或运行 docker compose -p nodehub exec nodehub /nodehub -show-setup-key'

#!/bin/sh
# Install or upgrade one NodeHub instance on a Linux server with local Docker.
set -eu

version=0.1.16
# The ZIP build changes only the image source. Both editions use this menu.
offline=false
bundle=
compose_sha256=f6612e650dd32b71b97c1620b8c4eeb14a5386425a1639521d5594f8a807b36c
offline_sha256=b2763fc9e89836b49246198ed36f9dfa0d62427f96c09d0c065491ec3d690eca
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
reconfigure=false
update=false
tls_cert_source=
tls_key_source=
tls_dir=
new_tls_dir=
acme=
email=
dns_file=
prompt_dns=false
accept_terms=false
bind_choice=
restore_entry=false
cert_action=status
challenge_port=
port_only=false
settings_file=.env
probe_resolve=
installed_version=
expected_version=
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

  --update               检查最新正式版并原地升级，沿用入口和数据
  --upgrade              升级到当前安装包版本，沿用已有入口
  --reconfigure          只修改入口或端口，保持当前应用版本
  --diagnose             检查服务与入口，提供故障提示
  --direct 地址          通过域名或 IPv4 和自选端口直接访问 HTTP
  --domain 网址          对接已有 HTTPS 反代，可粘贴完整网址
  --tls 网址             独立 HTTPS，可使用已有证书或自动申请
  --acme 方法            http、tls、cloudflare-device、cloudflare、alidns、tencentcloud 或 huaweicloud
  --email 邮箱           ACME 账户邮箱
  --accept-terms         同意 Let's Encrypt 订户协议，允许申请和自动续期
  --dns-file 文件        DNS 凭据文件，只在 DNS 验证时使用
  --cert 操作            status、check、force、pause、resume、webhook 或 logs
  --proxy                输出当前入口的 Nginx、Caddy 和宝塔配置
  --restore-entry        恢复上次入口，保留当前镜像和数据
  --bind IPv4            HTTP 直连仅发布在指定网卡
  --tls-cert 文件        PEM 完整证书链文件，不上传到第三方
  --tls-key 文件         对应的无密码 PEM 私钥文件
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
        --ip|--domain|--direct|--tls)
            [ "$#" -ge 2 ] || fail "$1 缺少地址。"
            choose_mode "${1#--}"
            host=$2
            shift ;;
        --tls-cert|--tls-key)
            [ "$#" -ge 2 ] || fail "$1 缺少文件路径。"
            if [ "$1" = --tls-cert ]; then
                [ -z "$tls_cert_source" ] || fail '--tls-cert 不能重复。'
                tls_cert_source=$2
            else
                [ -z "$tls_key_source" ] || fail '--tls-key 不能重复。'
                tls_key_source=$2
            fi
            shift ;;
        --acme|--email|--dns-file|--bind|--cert)
            [ "$#" -ge 2 ] && [ -n "$2" ] || fail "$1 缺少参数。"
            case "$1" in
                --acme) [ -z "$acme" ] || fail '重复的验证方式。'; acme=$2 ;;
                --email) [ -z "$email" ] || fail '重复的邮箱。'; email=$2 ;;
                --dns-file) [ -z "$dns_file" ] || fail '重复的 DNS 文件。'; dns_file=$2 ;;
                --bind) bind_choice=$2 ;;
                --cert) action=e; cert_action=$2 ;;
            esac
            shift ;;
        --accept-terms) accept_terms=true ;;
        --proxy) action=p ;;
        --restore-entry) restore_entry=true; reconfigure=true ;;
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
        --diagnose) action=d ;;
        --reconfigure) reconfigure=true ;;
        --update) update=true ;;
        /*) [ -z "$directory" ] || fail '只能指定一个安装目录。'; directory=$1 ;;
        --upgrade) upgrade=true ;;
        --confirm-ip) ip_confirmed=true ;;
        --confirm-funnel) funnel_confirmed=true ;;
        *) fail "未知选项 $1。请使用 --help。" ;;
    esac
    shift
done

# Normalize browser addresses without evaluating user input.
normalize_domain() {
    value=$(printf '%s' "$host" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')
    case "$value" in https://*) value=${value#https://} ;; *://*) return 1 ;; esac
    value=${value%/}
    address_port=
    case "$value" in *:*)
        address_port=${value##*:}
        value=${value%:*}
        valid_port "$address_port" || return 1
        [ "$https_set" = false ] || [ "$https_port" = "$address_port" ] || return 1
        ;;
    esac
    valid_domain "$value" || { [ "$mode" = tls ] && valid_ipv4 "$value"; } || return 1
    if [ -n "$address_port" ]; then https_port=$address_port; https_set=true; fi
    host=$(printf '%s' "$value" | tr '[:upper:]' '[:lower:]')
}
normalize_direct() {
    value=$(printf '%s' "$host" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')
    case "$value" in http://*) value=${value#http://} ;; *://*) return 1 ;; esac
    value=${value%/}
    address_port=
    case "$value" in *:*)
        address_port=${value##*:}
        value=${value%:*}
        valid_port "$address_port" || return 1
        [ "$port_set" = false ] || [ "$port" = "$address_port" ] || return 1
        ;;
    esac
    case "$value" in localhost|*.localhost|*.local) return 1 ;; esac
    valid_ipv4 "$value" || valid_domain "$value" || return 1
    if [ -n "$address_port" ]; then port=$address_port; port_set=true; fi
    host=$(printf '%s' "$value" | tr '[:upper:]' '[:lower:]')
}
{ [ "$mode" != domain ] && [ "$mode" != tls ]; } || normalize_domain || fail '请输入 HTTPS 域名或完整根网址，不能包含路径、密码或冲突的端口。'
[ "$mode" != direct ] || normalize_direct || fail '请输入 IPv4、域名或 http://地址:端口/。'
[ "$reconfigure" = false ] || { [ "$upgrade" = false ] && [ "$update" = false ]; } || fail '修改入口与应用升级请分开执行。'
[ "$update" = false ] || { [ "$upgrade" = false ] && [ -z "$mode" ] && [ "$port_set" = false ] &&
    [ "$https_set" = false ] && [ "$funnel_port_set" = false ] && [ "$ip_confirmed" = false ] && [ "$funnel_confirmed" = false ] && [ -z "$tls_cert_source$tls_key_source" ]; } || fail '--update 不接受入口或版本参数。'

valid_email() {
    case "$1" in ''|*[!a-zA-Z0-9@._+-]*|*@*@*|@*|.*|*..*|*.@*|*@) return 1 ;; esac
    case "$1" in *@*) valid_domain "${1#*@}" ;; *) return 1 ;; esac
}
resolve_dns() {
    [ -r "$dns_file" ] && [ -f "$dns_file" ] && [ "$(wc -c < "$dns_file")" -le 4096 ] || fail '请指定可读的 DNS 凭据文件，最多 4 KiB。'
    dns_file=$(readlink -f "$dns_file") || fail '无法定位 DNS 凭据文件。'
    LC_ALL=C ls -ldn "$dns_file" | awk 'NR==1 && substr($1,5,6)=="------" {ok=1} END {exit !ok}' ||
        fail 'DNS 凭据应仅允许所有者读取，请先设置文件权限 chmod 600。'
}
# Cloudflare account token template. Zone Read and DNS Write only. Leave
# resource selection to the owner, without sending hostnames to a third party.
cloudflare_guide() {
    printf '%s\n' '' 'Cloudflare · 首次授权，升级和自动续期沿用这份令牌' \
        '打开下面的官方链接，选择账号，确认「区域读取」和「DNS 编辑」。' \
        'https://dash.cloudflare.com/?to=/:account/api-tokens&permissionGroupKeys=%5B%7B%22key%22%3A%22zone%22%2C%22type%22%3A%22read%22%7D%2C%7B%22key%22%3A%22dns%22%2C%22type%22%3A%22edit%22%7D%5D&name=NodeHub%20DNS' \
        "资源只选 $host 所在的区域，核对后创建令牌。不要选所有区域。" \
        '若无法使用模板，可在个人资料 → API 令牌中按上述权限创建。' \
        '只粘贴令牌本身，无需 API_TOKEN= 前缀。不要使用全局 API 密钥。' >&2
}
# Keep secrets out of command arguments, exported variables and terminal history.
# The subshell owns its TTY cleanup, leaving the installation rollback trap intact.
write_dns_credentials() (
    set +x
    unset secret_value
    tty_state=$(stty -g) || fail '请在交互终端输入 DNS 凭据。'
    trap 'stty "$tty_state"; printf "\n" >&2' EXIT
    trap 'exit 1' INT TERM HUP
    stty -echo || exit 1
    if [ "$acme" = cloudflare ]; then
        fields=API_TOKEN
        cloudflare_guide
    else fields='ACCESS_KEY_ID ACCESS_KEY_SECRET'; fi
    for field in $fields; do
        printf '输入 %s 的值（不回显，留空取消）。 ' "$field" >&2
        IFS= read -r secret_value && [ -n "$secret_value" ] || fail '已取消。'
        printf '\n' >&2
        if [ "$field" = API_TOKEN ]; then
            secret_value=${secret_value#API_TOKEN=}
            case "$secret_value" in ''|*[[:space:]]*) fail '令牌为空或包含空格，请重新复制。' ;; esac
        fi
        printf '%s=%s\n' "$field" "$secret_value"
    done
)
if [ -n "$acme$email$dns_file" ] || [ "$accept_terms" = true ]; then
    [ "$mode" = tls ] && [ -n "$acme" ] && [ -z "$tls_cert_source$tls_key_source" ] || fail '自动申请仅用于 --tls，不能混用自备证书。'
    [ "$accept_terms" = true ] && valid_email "$email" || fail '自动申请需要 --email 和 --accept-terms。请先阅读 https://letsencrypt.org/repository/'
    case "$acme" in
        http|tls) [ -z "$dns_file" ] || fail '仅 DNS 验证使用凭据文件。' ;;
        cloudflare-device) [ -z "$dns_file" ] || fail '浏览器授权无需凭据文件。' ;;
        cloudflare|alidns|tencentcloud|huaweicloud) resolve_dns ;;
        *) fail '未知 ACME 验证方式。' ;;
    esac
fi
if [ -n "$bind_choice" ]; then
    { [ "$mode" = direct ] || [ "$mode" = ip ]; } && { [ "$bind_choice" = 0.0.0.0 ] || valid_ipv4 "$bind_choice"; } || fail '请用 --direct 或 --ip 配合有效的网卡 IPv4。'
fi
if [ "$restore_entry" = true ]; then
    [ -z "$mode$tls_cert_source$tls_key_source$action" ] && [ "$port_set$https_set$funnel_port_set" = falsefalsefalse ] || fail '恢复入口不接受其他配置。'
fi
# Resolve CLI paths before changing to the installed project directory.
resolve_certificate_sources() {
    [ -n "$tls_cert_source$tls_key_source" ] || return 0
    [ -n "$tls_cert_source" ] && [ -n "$tls_key_source" ] || fail '请同时提供证书和私钥。'
    [ -f "$tls_cert_source" ] && [ -r "$tls_cert_source" ] && [ -f "$tls_key_source" ] && [ -r "$tls_key_source" ] || fail '无法读取证书或私钥文件。'
    tls_cert_source=$(readlink -f "$tls_cert_source") || fail '无法定位证书文件。'
    tls_key_source=$(readlink -f "$tls_key_source") || fail '无法定位私钥文件。'
    [ "$(wc -c < "$tls_cert_source")" -le 524288 ] && [ "$(wc -c < "$tls_key_source")" -le 65536 ] || fail '证书或私钥文件过大。'
}
resolve_certificate_sources
[ "$(uname -s)" = Linux ] || fail '请在部署 NodeHub 的 Linux 服务器上打开菜单。'
need docker
need curl
need sha256sum
if [ -n "$action" ]; then
    [ -z "$mode" ] && [ "$port_set" = false ] && [ "$https_set" = false ] &&
        [ "$funnel_port_set" = false ] && [ "$upgrade" = false ] &&
        [ "$ip_confirmed" = false ] && [ "$funnel_confirmed" = false ] &&
        [ "$reconfigure" = false ] && [ "$update" = false ] && [ -z "$tls_cert_source$tls_key_source" ] || fail '--status 不接受部署参数。'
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
if [ -n "${NODEHUB_BIND+x}${NODEHUB_PORT+x}${COOKIE_SECURE+x}${PUBLIC_BASE_URL+x}${COMPOSE_ENV_FILES+x}${COMPOSE_DISABLE_ENV_FILE+x}${NODEHUB_TLS_READ_ONLY+x}${NODEHUB_TLS_DIR+x}${TLS_CERT_FILE+x}${TLS_KEY_FILE+x}${TLS_HOSTNAME+x}${ACME_METHOD+x}${ACME_EMAIL+x}" ]; then
    fail '请先取消已导出的 NodeHub 访问变量和自定义 Compose 环境文件，避免覆盖 .env。'
fi
nodehub_compose() { nodehub_docker compose --env-file .env --project-name "$project" --file "$manifest" "$@"; }

# Only accept unmodified release manifests. Never evaluate a discovered .env.
official_manifest() {
    digest=$(sha256sum "$1") || return 1
    case "${digest%% *}" in
        "$compose_sha256"|"$offline_sha256"|\
        3be0937c7efa98f846b0b0f47be62d75cf7d5b275851e70bf0fda3019d852a0f|\
        6a0580f12f7b06039f4815e26bb642d7c8f911bb877cc48932f4810c9ff45b66|\
        177a88a0d550f9047b8412f19e4eb95d16ca7694bb85153c4ececa0abc7eb67a|\
        e0838f52196aefbda523ff748aa11e6a68d430c9798a4d624b90c5b5d5227653|\
        daaa429d89cd9513e910ee3e5fc2b559c4a408235aace2da6c9bd55a6d682ded|\
        1137882366c4ee4c26faa054193c570d82bf2130506cef023b160200597e34bb|\
        1b3bbdd510263ed42984a64325ce22197186d9683875f5a4baf22be48c39d0b9|\
        0b5c0df596ee009ea6e912593480176f7eaa99375e8aea7807013a61358cfbb1|\
        63a57c946304d7e41007cd08718c5f5393c884310cdc354c410bf986bccc9a90|\
        e7b8ba09483be0370b3037ca691b1ed6d28cd194431b6045dd51738d9dfe2816|\
        856e2c875602515cce4ef1978cc0a26a5a1a71f687234890419e02140f3b8bd9|\
        b40706cb92922ed1281dbd7acb562800650d746e405d3c99dc29dabaf6cb9a3f|\
        b4db3fb41df63bcd8971ea5c5197465da77d5fdb91a699e8d4623c822b1c3e74|\
        250b3cc4c20de4fdcc9cb2e3161b8562b3e80e7af308e0d566b98316dedf25fb|\
        7059a630b9020bb3b69f9ecc23ede3aa4c48366fd330d972750fdf2452f2daff|\
        139df56782e87167a060803f1c823b446120f2349ac41a4f7ff798ec09c75247|\
        8381100a860377a16f04f9c746be2596b36e21e4673f1d1189cc853aff1f6d72|\
        632c187b8c79d8610df7ce81a75cc648543dd18e5783aa3ba82ba45098c0580b|\
        49d11d2131670f3a6a8ee413c6ec9507cfc274b0744f686f98b373a8c803600f|\
        8a507b87e63c83cf9ac061bb96c94104e89c703f9d285a8e2050edfab5865987|\
        d3cb5a188c9cba024362eb06cb6fce5e0fe889719d8410cd8732207f7066d97e|\
        0dc3d29e9f00cb062dd90080417dc00877646628e90fb0e8191e1fdf44ff837b|\
        da6e36fe0c66a945bfbafb256a9cbfa4b1f394f47877a626f665f55a31425db9|\
        03a0909c1dcd095d79960df4c2834f79959822c631605970e2540b810a2c3652|\
        e190b5e724636c2f26dfb2c2167c701087e27be838751105df2f14dab3f0806a|\
        be4453c81c10fbf4a7e9d695270000cffbed9d98bf14657783545c2115925425|\
        fcd3a75d26d935df46212c296af878657e906811f4c1fb487f215cceab5a92d3|\
        58c5371dba9fd428bb3a59032e9b73ad4a484c955e27036517a7d1d24019399a|\
        0ab100a6d16a4e4a197a28e2f3d2245bc7fed1991b28e9192e109a89f2d5a9eb|\
        d3d140a9c199706fbf4d210fe2e92d9d7dd9b24edc1d9cece28154489a2ccef2|\
        717196d165dcbbb425e6c8c7f47a2c8f004b7e606c2186baf0ab7d15b62fa08e|\
        ca8bee590978190ed4427a21f6ea59578fa09df3cda6e236d08ea18e7c1c1b87|\
        ed3589647921e9867f45527bd52a12baa50d39a6a00dc948a6613d6f878430b8|\
        0b0aa8e41a7bee5ea4ec5b331e41db2058f56b793e3bb48eeeb508bfdb1bd334|\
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
        info=$(nodehub_docker inspect -f '{{index .Config.Labels "com.docker.compose.service"}} {{.Config.Image}} {{range .Mounts}}{{if eq .Type "volume"}}{{.Name}}:{{.Destination}}{{end}}{{end}}' "$containers")
        # Accept released patch versions in this minor line, including this build.
        # Derive the upper bound from the menu version on every upgrade/status check.
        printf '%s\n' "$info" | awk -v current="$version" '
            NR == 1 && /^nodehub (ghcr[.]io\/mini3535\/)?nodehub:([0-9]+[.][0-9]+[.][1-9][0-9]*(-cloudflare)?|latest) nodehub_nodehub-data:\/data$/ {
                sub(/^.*:/, "", $2)
                split(current, c, /[.]/)
                sub(/-cloudflare$/, "", $2)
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
    if [ ! -d "$directory" ] && [ -n "$action" ]; then
        inspect_project
        [ -n "$containers" ] || fail '项目目录不存在，且未找到已安装容器。'
    else
        if [ ! -d "$directory" ]; then
            (umask 077; mkdir -p "$directory")
        fi
        cd -P "$directory" || fail '无法进入项目目录。'
    fi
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
            /^(NODEHUB_BIND|NODEHUB_PORT|COOKIE_SECURE|PUBLIC_BASE_URL|NODEHUB_ENTRY|NODEHUB_HOST|NODEHUB_HTTPS_PORT|NODEHUB_TLS_DIR|NODEHUB_TLS_READ_ONLY|TLS_CERT_FILE|TLS_KEY_FILE|TLS_HOSTNAME|ACME_METHOD|ACME_EMAIL)=[^[:space:]$]*$/ {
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
    if [ "$was_running" != true ] || { [ "$1" != "$current_port" ] && [ "$1" != "${own_challenge:-}" ]; }; then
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
# The DNS provider does not tell us whether the record is proxied. Suggest
# a compatible port, but keep custom ports available for DNS-only records.
# https://developers.cloudflare.com/fundamentals/reference/network-ports/
cloudflare_ports='443 8443 2053 2083 2087 2096'
cloudflare_port_supported() {
    case " $cloudflare_ports " in *" $1 "*) return 0 ;; *) return 1 ;; esac
}
cloudflare_port_hint() {
    printf '如果开启了 Cloudflare 代理（橙云），默认不支持 HTTPS 端口 %s。\n' "$1" >&2
    printf '橙云可用 %s。仅 DNS 解析（灰云）可用自选端口，请确认允许直连。\n' "$cloudflare_ports" >&2
}
check_port() {
    valid_port "$port" || { printf '%s\n' '端口必须为 1 到 65535 的整数。' >&2; return 1; }
    if { [ "$mode" = domain ] && [ "$port" = "$https_port" ]; } ||
        { [ "$mode" = keep ] && [ "$previous_mode" = domain ] && [ "$port" = "$previous_https" ]; }; then
        printf '%s\n' '同机反代的 HTTPS 端口和 NodeHub 本机端口必须不同。' >&2
        return 1
    fi
    if [ "$port" = 80 ] && [ "$acme" = http ]; then
        printf '%s\n' 'HTTP 验证需要独占 80，请为面板选择其他端口。' >&2
        return 1
    fi
    if port_taken "$port"; then
        printf '端口 %s 已被占用。保留原服务，请换一个端口。\n' "$port" >&2
        return 1
    fi
}
choose_port() {
    if [ "$interactive" = true ] && [ "$port_set" = true ] && [ "$restore_entry" = false ] && ! check_port; then port_set=false; fi
    if [ "$port_set" = true ] || [ "$interactive" = false ] || { [ "$mode" = keep ] && [ "$port_only" = false ]; }; then
        check_port || fail '可用 --port 指定其他端口，或重新打开菜单。'
        return
    fi
    suggested=$port
    if ! valid_port "$suggested" || port_taken "$suggested" || { [ "$acme" = http ] && [ "$suggested" = 80 ]; } || { [ "$mode" = domain ] && [ "$suggested" = "$https_port" ]; }; then
        suggested=8787; if [ "$mode" = tls ]; then suggested=18443; fi
        end_port=$((suggested+100))
        while port_taken "$suggested" || { [ "$mode" = domain ] && [ "$suggested" = "$https_port" ]; }; do
            suggested=$((suggested+1))
            if [ "$suggested" -gt "$end_port" ]; then suggested=; break; fi
        done
    fi
    port_mode=$mode
    if [ "$mode" = keep ]; then port_mode=$previous_mode; fi
    if { [ "$acme" = cloudflare ] || [ "$acme" = cloudflare-device ]; }; then
        if [ "$previous_mode" != tls ] || [ "$suggested" != "$previous_port" ]; then
            for candidate in $cloudflare_ports; do
                if ! port_taken "$candidate"; then suggested=$candidate; break; fi
            done
        fi
        printf 'Cloudflare 橙云支持的 HTTPS 端口为 %s。灰云可自选。\n' "$cloudflare_ports" >&2
    fi
    case "$port_mode" in
        tls) label='独立 HTTPS 的浏览器端口' ;;
        ip|direct) label='浏览器直连端口（例如 8969）' ;;
        domain) label='NodeHub 本机端口，供反代连接' ;;
        *) label='NodeHub 本机端口' ;;
    esac
    while :; do
        ask "$label [$suggested]，输入 q 取消。 "
        port=${answer:-$suggested}
        if check_port; then return; fi
    done
}
review_cloudflare_port() {
    while ! cloudflare_port_supported "$port"; do
        cloudflare_port_hint "$port"
        if [ "$interactive" = false ]; then return; fi
        custom_port=$port
        while :; do
            ask "回车保留 $custom_port，或输入新端口。 "
            port=${answer:-$custom_port}
            if [ "$port" = "$custom_port" ]; then return; fi
            if check_port; then break; fi
        done
    done
}
https_origin() {
    origin="https://$host"
    if [ "$1" != 443 ]; then origin="$origin:$1"; fi
}
# Metadata identifies the browser entry, not the subscription base URL. Older
# installations have no metadata. Never infer a remote host from a bind IP.
setting() {
    if [ -f "$settings_file" ]; then sed -n "s/^$1=//p" "$settings_file"; fi
}
load_entry() {
    previous_acme=$(setting ACME_METHOD)
    case "$(setting NODEHUB_TLS_READ_ONLY):$previous_acme" in
        :*|true:*) : ;;
        false:cloudflare-device) : ;;
        *) fail '仅 Cloudflare 浏览器授权允许写入受限授权目录。' ;;
    esac
    previous_email=$(setting ACME_EMAIL)
    previous_mode=$(setting NODEHUB_ENTRY)
    previous_host=$(setting NODEHUB_HOST)
    previous_https=$(setting NODEHUB_HTTPS_PORT)
    previous_tls_dir=$(setting NODEHUB_TLS_DIR)
    case "$previous_tls_dir" in ''|./tls|.nodehub-tls.[a-zA-Z0-9]*|./.nodehub-tls.[a-zA-Z0-9]*) ;; *) fail '请核对证书目录设置。' ;; esac
    case "$previous_tls_dir" in *[!a-zA-Z0-9./-]*|*..*|*.nodehub-tls.*/*) fail '证书目录必须是项目内的受管目录。' ;; esac
    previous_port=$(setting NODEHUB_PORT)
    previous_port=${previous_port:-8787}
    previous_bind=$(setting NODEHUB_BIND)
    previous_bind=${previous_bind:-127.0.0.1}
    previous_secure=$(setting COOKIE_SECURE)
    previous_secure=${previous_secure:-false}
    current_port=
    if [ "$settings_file" = .env ] && [ -n "$containers" ]; then
        mapping=$(nodehub_docker inspect -f '{{range index .HostConfig.PortBindings "8787/tcp"}}{{.HostIp}}:{{.HostPort}}{{end}}' "$containers")
        live_secure=$(nodehub_docker inspect -f '{{range .Config.Env}}{{if eq (index (split . "=") 0) "COOKIE_SECURE"}}{{.}}{{end}}{{end}}' "$containers")
        current_port=${mapping##*:}
        previous_port=$current_port
        previous_bind=${mapping%:*}
        previous_secure=${live_secure#COOKIE_SECURE=}
    fi
    valid_port "$previous_port" || fail '无法识别原服务的端口，请核对项目配置。'
    case "$previous_bind" in 127.0.0.1|0.0.0.0) ;; *) valid_ipv4 "$previous_bind" || fail '请核对原项目的监听地址。' ;; esac
    case "$previous_secure" in true|false) ;; *) fail '请核对 COOKIE_SECURE。' ;; esac
    case "$previous_mode:$previous_bind:$previous_secure" in
        domain:127.0.0.1:true|funnel:127.0.0.1:true)
            valid_domain "$previous_host" && valid_port "$previous_https" || fail '请核对保存的 HTTPS 入口。'
            if [ "$previous_mode" = funnel ]; then
                case "$previous_host:$previous_https" in *.*.ts.net:443|*.*.ts.net:8443|*.*.ts.net:10000) ;; *) fail '请核对原 Funnel 入口。' ;; esac
            fi ;;
        tls:0.0.0.0:true)
            valid_port "$previous_https" && [ "$previous_https" = "$previous_port" ] && [ "$(setting TLS_HOSTNAME)" = "$previous_host" ] || fail '请核对独立 HTTPS 入口。'
            if [ -n "$previous_acme" ]; then
                valid_domain "$previous_host" && valid_email "$previous_email" && [ -z "$(setting TLS_CERT_FILE)$(setting TLS_KEY_FILE)" ] || fail '请核对自动证书配置。'
                case "$previous_acme" in
                    http|tls) : ;;
                    cloudflare|cloudflare-device|alidns|tencentcloud|huaweicloud) [ -n "$previous_tls_dir" ] || fail '缺少 DNS 凭据目录。' ;;
                    *) fail '未知验证方式。' ;;
                esac
            else
                { valid_domain "$previous_host" || valid_ipv4 "$previous_host"; } && [ -n "$previous_tls_dir" ] && [ "$(setting TLS_CERT_FILE)" = /tls/cert.pem ] && [ "$(setting TLS_KEY_FILE)" = /tls/key.pem ] || fail '请核对保存的独立 HTTPS 配置。'
            fi ;;
        ip:*:false) valid_ipv4 "$previous_host" || fail '请核对保存的 IP 地址。' ;;
        direct:*:false) valid_ipv4 "$previous_host" || valid_domain "$previous_host" || fail '请核对保存的直连地址。' ;;
        *:127.0.0.1:false) previous_mode=local; previous_host=; previous_https= ;;
        *) previous_mode=unknown; previous_host=; previous_https= ;;
    esac
    if [ -n "$previous_acme$previous_email" ] && [ "$previous_mode" != tls ]; then fail '自动证书仅用于独立 HTTPS。'; fi
    if [ "$port_set" = false ]; then port=$previous_port; fi
}
previous_origin() {
    host=$previous_host
    case "$previous_mode" in
        domain|funnel|tls) https_origin "$previous_https" ;;
        ip|direct) origin="http://$host:$port" ;;
        local) origin="http://127.0.0.1:$port" ;;
        *) origin= ;;
    esac
}
show_existing() {
    case "$previous_mode" in
        tls) entry_label='独立 HTTPS' ;;
        domain) entry_label='已有 HTTPS 反代' ;;
        funnel) entry_label='Tailscale Funnel' ;;
        local) entry_label='仅本机 HTTP' ;;
        direct|ip) entry_label='HTTP 直连' ;;
        *) entry_label='待设置' ;;
    esac
    container_state='尚无容器'
    if [ -n "$containers" ]; then
        if [ "$was_running" = true ]; then container_state=运行中; else container_state=已停止; fi
    fi
    printf '访问方式  %s · 容器%s\n' "$entry_label" "$container_state"
    printf '当前映射  %s:%s → 容器 8787\n' "$previous_bind" "$previous_port"
    case "$previous_mode" in
        unknown) printf '%s\n' '尚未保存管理网址，选 c 设置浏览器入口。' ;;
        *)
            (port=$previous_port; previous_origin; printf '上次配置  %s/\n' "$origin") ;;
    esac
}
# Recommendations never modify the proxy or take ownership of another port.
recommend_access() {
    printf '\n%s\n' '检查服务器入口' >&2
    proxies=
    for tool in nginx caddy 1pctl; do
        if command -v "$tool" >/dev/null 2>&1; then proxies="$proxies $tool"; fi
    done
    if [ -d /www/server/panel ]; then proxies="$proxies 宝塔"; fi
    proxy_images=$(nodehub_docker ps --no-trunc --format '{{.Image}}' | awk -F/ '{split($NF,a,":"); if (a[1]~/^(nginx|caddy|openresty|nginx-proxy-manager|traefik)$/) print a[1]}' | sort -u | tr '\n' ' ')
    if [ -n "$proxy_images" ]; then proxies="$proxies $proxy_images"; fi
    for common_port in 80 443 8787 18443; do
        if port_taken "$common_port"; then printf '  端口 %s 已被占用，保留原服务。\n' "$common_port" >&2
        elif [ "$was_running" = true ] && { [ "$common_port" = "$current_port" ] || [ "$common_port" = "$own_challenge" ]; }; then
            printf '  端口 %s 由当前 NodeHub 使用。\n' "$common_port" >&2
        else printf '  端口 %s 未发现占用。\n' "$common_port" >&2; fi
    done
    recommended=3
    if [ -n "$proxies" ]; then
        recommended=2
        printf '检测到 %s。能为面板设置 HTTPS 站点时，推荐选 2，免填 DNS 令牌。\n' "$proxies" >&2
    elif port_taken 80 && port_taken 443; then
        printf '%s\n' '80、443 都在使用。能管理现有 HTTPS 站点可选 2，免填 DNS 令牌。' \
            '需要独立端口选 3，可导入已有证书。让 NodeHub 通过 DNS 自动签发时才需要授权。' >&2
    else
        printf '%s\n' '有公网域名推荐选 3 自动申请证书。仅供本机测试可选 1。' >&2
    fi
}
# An existing HTTPS site can serve the same hostname. Its public listener
# is independent of the standalone port the user may have typed earlier.
switch_to_proxy() {
    valid_domain "$host" || return 1
    mode=domain; acme=; email=; prompt_dns=false; dns_file=; tls_dir=
    https_set=false; https_port=443
    if [ "$previous_mode" = domain ] && [ "$previous_host" = "$host" ]; then https_port=$previous_https; fi
    printf '沿用 %s，由已有站点提供证书。请在该站点设置反代，NodeHub 不会修改原站点。\n' "$host" >&2
}
find_certificate() {
    suggested_cert=; suggested_key=
    for cert_path in "/etc/letsencrypt/live/$host" "/www/server/panel/vhost/cert/$host" "$PWD/tls"; do
        for names in fullchain.pem:privkey.pem cert.pem:key.pem; do
            if [ -f "$cert_path/${names%:*}" ] && [ -f "$cert_path/${names#*:}" ]; then
                suggested_cert=$cert_path/${names%:*}; suggested_key=$cert_path/${names#*:}
                return
            fi
        done
    done
}
choose_certificate() {
    default_cert=1
    if valid_ipv4 "$host"; then default_cert=2; fi
    if [ "$previous_mode" = tls ] && [ "$previous_host" = "$host" ] && [ -z "$previous_acme" ]; then default_cert=2; fi
    if [ "$previous_mode" = tls ] && [ "$previous_host" = "$host" ] && { [ "$previous_acme" = cloudflare ] || [ "$previous_acme" = cloudflare-device ]; } &&
        [ -d "$previous_tls_dir" ] && [ ! -L "$previous_tls_dir" ]; then default_cert=r; fi
    while :; do
        printf '%s\n' '' '独立 HTTPS · 证书来源' >&2
        if [ "$default_cert" = r ]; then printf '%s\n' '  r. 沿用此域名的 Cloudflare 授权和证书 · 重新授权选 1' >&2; fi
        printf '%s\n' '  1. 自动申请免费证书 · 公网域名，自动续期和热加载' \
            '  2. 已有证书和私钥 · 免填 DNS 令牌，支持含 IP 地址的证书' >&2
        if valid_domain "$host"; then printf '%s\n' '  p. 改用已有 HTTPS 站点 · 保留域名，免填令牌' >&2; fi
        printf '%s\n' '  0. 返回访问方式' >&2
        ask "选择证书来源 [$default_cert]。 "
        case "${answer:-$default_cert}" in
            0) return 1 ;;
            r) if [ "$default_cert" = r ]; then
                   acme=$previous_acme; email=$previous_email; tls_dir=$previous_tls_dir
                   return 0
               fi
               printf '%s\n' '此域名没有可沿用的 Cloudflare 授权。' >&2 ;;
            p) if switch_to_proxy; then return 0; fi; printf '%s\n' '已有 HTTPS 反代需要域名。' >&2 ;;
            1) if valid_domain "$host"; then break; fi; printf '%s\n' '自动申请需要公网域名。' >&2 ;;
            2)
                find_certificate
                ask "PEM 完整证书链文件路径${suggested_cert:+ [$suggested_cert]}。 "
                tls_cert_source=${answer:-$suggested_cert}
                ask "PEM 私钥文件路径（无密码）${suggested_key:+ [$suggested_key]}。 "
                tls_key_source=${answer:-$suggested_key}
                [ -n "$tls_cert_source$tls_key_source" ] || fail '独立 HTTPS 需要证书和私钥。'
                resolve_certificate_sources
                return 0 ;;
            *) printf '%s\n' '请选择菜单中列出的选项。' >&2 ;;
        esac
    done
    recommended_challenge=1
    if port_taken 80; then recommended_challenge=2; if port_taken 443; then recommended_challenge=3; fi; fi
    printf '%s\n' '' '请选择域名验证方式，续期时也需要这些条件。' \
        '  1. HTTP 验证 · 公网 TCP 80 直达本机，免填令牌' \
        '  2. TLS 验证 · 公网 TCP 443 直达本机，免填令牌' \
        '  3. DNS 验证 · 无需占用 80、443，首次需要 DNS 授权' \
        '  p. 改用已有 HTTPS 站点，免填令牌    0. 返回访问方式' >&2
    while :; do
        ask "验证方式 [$recommended_challenge]。 "
        case "${answer:-$recommended_challenge}" in
            1) if ! port_taken 80; then acme=http; break; fi; printf '%s\n' '80 已被占用，请改选 TLS 或 DNS 验证。' >&2 ;;
            2) if ! port_taken 443; then acme=tls; break; fi; printf '%s\n' '443 已被占用，请改选 HTTP 或 DNS 验证。' >&2 ;;
            3)
                printf '%s\n' '  1. Cloudflare 浏览器授权 · 无需创建或粘贴令牌' \
                    '  t. Cloudflare 手动令牌    2. 阿里云 DNS    3. 腾讯云 DNSPod    4. 华为云 DNS' \
                    '  f. 使用 Cloudflare 凭据文件    p. 改用已有 HTTPS 站点，免填令牌' >&2
                ask '选择 DNS 服务商，输入 0 返回。 '
                case "$answer" in
                    1)
                        acme=cloudflare-device; prompt_dns=false
                        printf '%s\n' '最后一步打开 Cloudflare 官方设备授权链接，登录并确认权限即可。' \
                            '程序自动保存和刷新授权。会按需下载含官方 CLI 的镜像，仍只运行一个容器。' \
                            '授权范围以官方确认页为准。需要单区域令牌可返回后选 t。' >&2
                        break ;;
                    t) acme=cloudflare; prompt_dns=true; break ;;
                    f) acme=cloudflare; printf '%s\n' '文件只需一行 API_TOKEN=令牌' >&2 ;;
                    p) switch_to_proxy; return 0 ;;
                    2) acme=alidns ;;
                    3) acme=tencentcloud ;;
                    4) acme=huaweicloud ;;
                    0) return 1 ;;
                    *) printf '%s\n' '请选择已有的服务商。' >&2; continue ;;
                esac
                if [ "$acme" != cloudflare ]; then printf '%s\n' '文件用两行分别填写 ACCESS_KEY_ID=标识 和 ACCESS_KEY_SECRET=密钥。' >&2; fi
                printf '%s\n' '只授予目标域名的必要权限。已有凭据文件可填写路径，切勿在路径处粘贴密钥。' >&2
                ask '服务器上的凭据文件路径 [回车后在向导中隐藏输入]。 '
                if [ -n "$answer" ]; then dns_file=$answer; resolve_dns; else prompt_dns=true; fi
                break ;;
            p) switch_to_proxy; return 0 ;;
            0) return 1 ;;
            *) printf '%s\n' '请选择 1、2、3、p 或 0。' >&2 ;;
        esac
    done
    while :; do
        ask "证书联系邮箱${previous_email:+ [$previous_email]}。 "
        if [ "$answer" = p ]; then switch_to_proxy; return 0; fi
        email=${answer:-$previous_email}
        if valid_email "$email"; then break; fi
        printf '%s\n' '请输入有效邮箱。' >&2
    done
    printf '%s\n' "请阅读 Let's Encrypt 订户协议 https://letsencrypt.org/repository/" \
        '同意后将提交域名和邮箱，申请公开证书并自动续期。' >&2
    confirm '同意协议后才能申请证书。'
    accept_terms=true
    return 0
}

# Only display configuration. Do not edit or reload a third-party site.
proxy_guide() {
    [ "$previous_mode" = domain ] || fail '当前未选择已有 HTTPS 反代。请从 c → 2 设置域名和端口。'
    previous_origin
    cat <<PROXY
浏览器入口  $origin/
仅向公网开放 TCP $previous_https。宿主机反代使用 http://127.0.0.1:$previous_port
容器反代须接入 nodehub_default，把下面的上游改成 http://nodehub:8787。

Nginx · 替换证书路径后合并到现有站点，保留原始域名和端口
server {
    listen $previous_https ssl;
    server_name $host;
    ssl_certificate /etc/letsencrypt/live/$host/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/$host/privkey.pem;
    access_log off;
    client_max_body_size 32m;
    location / {
        proxy_set_header Host \$http_host;
        proxy_set_header X-Forwarded-Proto https;
        proxy_pass http://127.0.0.1:$previous_port;
    }
}

Caddy · 合并进现有 Caddyfile，证书由 Caddy 管理
$origin {
    reverse_proxy 127.0.0.1:$previous_port
}

宝塔 / 1Panel · 为 $host 添加站点，启用 HTTPS，设置监听端口 $previous_https。
将根路径 / 反向代理到上面的上游，发送域名填 \$http_host，不要改写路径。
检查并重载站点配置后运行 nh --diagnose 验证实际入口。以上配置仅展示，未修改已有网站。
PROXY
}
certificate_menu() {
    if [ "$previous_mode" != tls ]; then
        printf '%s\n' '独立 HTTPS 证书请从 c → 3 配置。已有反代和 Funnel 的证书由对应服务管理。' >&2
        return 1
    fi
    nodehub_docker exec "$containers" /nodehub -cert-action status || :
    printf '%s\n' '' '  1. 证书详情         2. 检查续期或重新读取证书' \
        '  3. 立即申请新证书   4. 暂停自动续期   5. 恢复续期' \
        '  6. 更换证书或验证方式   7. 续期日志   8. 失败通知' '  0. 返回' >&2
    while :; do
        ask '证书操作 [0]。 '
        case "${answer:-0}" in
            0) return 1 ;;
            1) cert_action=status ;;
            2) cert_action=check ;;
            3) printf '%s\n' '强制申请会占用 CA 配额。' >&2; confirm '请确认强制申请。'; cert_action=force ;;
            4) printf '%s\n' '暂停后证书可能过期。' >&2; confirm '请确认暂停。'; cert_action=pause ;;
            5) cert_action=resume ;;
            6) reconfigure=true; mode=tls; return 0 ;;
            7) cert_action=logs ;;
            8) cert_action=webhook ;;
            *) continue ;;
        esac
        action=e; return 0
    done
}
certificate_command() {
    [ "$previous_mode" = tls ] || fail '请先配置独立 HTTPS。反向代理和 Funnel 证书由相应服务管理。'
    case "$cert_action" in
        logs) nodehub_docker logs --tail 300 "$containers" 2>&1 | grep -E 'HTTPS (证书|提醒|连续失败|告警)' || printf '%s\n' '未找到最近的证书日志。'; return ;;
        webhook)
            if [ -t 0 ]; then
                printf '%s\n' '输入通知 Webhook 的 HTTPS 地址，输入 off 关闭。地址不会回显。' >&2
                tty_state=$(stty -g); trap 'stty "$tty_state"' EXIT; trap 'exit 1' INT TERM HUP
                stty -echo
                IFS= read -r hook || exit 1
                stty "$tty_state"; trap - EXIT INT TERM HUP
                printf '%s\n' "$hook" | nodehub_docker exec -i "$containers" /nodehub -cert-action webhook
            else
                nodehub_docker exec -i "$containers" /nodehub -cert-action webhook
            fi
            printf '%s\n' '通知设置已更新。'; return ;;
        status|check|force|pause|resume) nodehub_docker exec "$containers" /nodehub -cert-action "$cert_action" ;;
        *) fail '未知证书操作，请用 --help 查看。' ;;
    esac
    case "$cert_action" in pause) printf '%s\n' '自动续期已暂停。' ;; resume) printf '%s\n' '自动续期已恢复。' ;; esac
}


access_menu() {
    interactive=true
    printf '\nNodeHub v%s · 服务器管理\n' "$version" >&2
    if [ "$offline" = true ]; then printf '%s\n' '应用升级使用此离线包。' >&2; fi
    if [ "$existing" = true ]; then
        show_existing >&2
        printf '项目目录  %s\n' "$PWD" >&2
        printf '%s\n' '' '  s. 网址与状态（默认）    d. 诊断打不开的问题' \
            '  c. 修改访问方式或端口    u. 升级应用，保留入口和数据' \
            '  a. 只改端口，沿用域名和证书' \
            '  e. HTTPS 证书管理        p. 生成反代配置    v. 恢复上次入口' \
            '  l. 最近日志              k. 首次初始化密钥' \
            '  b. 启动    r. 重启       t. 停止    n. 修复快捷命令' '  q. 退出' >&2
        while :; do
            ask '选择管理操作 [s]。 '
            case "${answer:-s}" in
                a)
                    if [ "$previous_mode" = funnel ]; then printf '%s\n' 'Funnel 的端口和转发需一并修改，请选 c → 4。' >&2; continue; fi
                    if [ "$previous_mode" = domain ]; then
                        printf '%s\n' '此处仅修改本机上游端口。浏览器端口请选 c → 2，同时修改反代站点。' >&2
                    fi
                    reconfigure=true; mode=keep; port_only=true; return ;;
                e) if certificate_menu; then if [ -n "$action" ]; then return; fi; break; fi; continue ;;
                v) restore_entry=true; reconfigure=true; return ;;
                s|d|l|k|b|r|t|n|p) action=${answer:-s}; return ;;
                c) if [ -n "$containers" ]; then reconfigure=true; else upgrade=true; fi; break ;;
                0|u)
                    if [ "$found" = false ] && [ -z "$containers" ]; then
                        printf '%s\n' '仅发现保留的数据卷，选 c 重新设置入口并恢复服务。' >&2
                        continue
                    fi
                    if [ "$offline" = true ]; then upgrade=true; mode=keep; else update=true; fi
                    return ;;
                q) exit 0 ;;
                *) printf '%s\n' '请选择菜单中列出的操作。' >&2 ;;
            esac
        done
    fi
    recommend_access
    while :; do
        if [ -z "$mode" ]; then
            printf '%s\n' '' '选择浏览器访问方式' \
                '  1. IP 或域名 + HTTP 端口 · 仅本机或可信内网，明文访问' \
                '     http://192.168.1.10:8787' \
                '  2. 已有 HTTPS 反代 · 免填令牌，宝塔、1Panel、Nginx 或 Caddy' \
                '     https://panel.example.org' \
                '  3. 独立 HTTPS 端口 · 自动申请并续期，或使用已有证书' \
                '     https://panel.example.org:18443' \
                '  4. 免自有域名 HTTPS · Tailscale Funnel，需账号授权' '  q. 返回并退出' >&2
            ask "选择访问方式 [$recommended]。 "
            case "${answer:-$recommended}" in
                1) mode=direct ;;
                2) mode=domain ;;
                3) mode=tls ;;
                4) mode=funnel ;;
                q|0) exit 0 ;;
                *) printf '%s\n' '请选择菜单中列出的选项。' >&2; continue ;;
            esac
        fi
        if [ "$mode" != domain ] && [ "$mode" != tls ]; then break; fi
        if [ "$mode" = domain ]; then
            printf '%s\n' '已有站点负责 HTTPS 证书。选 p 可查看 Nginx、Caddy 和面板配置。' \
                '宿主机上游用 127.0.0.1，容器反代用共享网络中的 nodehub:8787。' >&2
        else
            printf '%s\n' '填公网域名后可自动申请证书。有 IPv4 证书时也可填 IP。' >&2
        fi
        suggested_host=
        if [ "$previous_mode" = "$mode" ]; then
            suggested_host=$previous_host
            if [ "$previous_https" != 443 ]; then suggested_host="$suggested_host:$previous_https"; fi
            https_port=$previous_https
        fi
        while :; do
            ask "浏览器 HTTPS 网址或域名${suggested_host:+ [$suggested_host]}。 "
            host=${answer:-$suggested_host}
            if normalize_domain; then break; fi
            printf '%s\n' '可填写 https://panel.example.org:8443/，只支持根路径。' >&2
        done
        if [ "$mode" = tls ] && ! choose_certificate; then
            mode=; host=; https_set=false; https_port=443; acme=; email=; dns_file=; prompt_dns=false
            continue
        fi
        if [ "$mode" = domain ] && [ "$https_set" = false ]; then
            while :; do
                ask "浏览器 HTTPS 端口 [$https_port]。 "
                if valid_port "${answer:-$https_port}"; then https_port=${answer:-$https_port}; break; fi
                printf '%s\n' '端口必须为 1 到 65535 的整数。' >&2
            done
        fi
        break
    done
    if [ "$mode" = direct ]; then
        printf '%s\n' '按 Enter 只允许服务器本机访问。输入 IPv4 或域名监听所有网卡，输入 lan 绑定指定网卡。' >&2
        while :; do
            ask '浏览器访问地址 [本机]。 '
            case "$answer" in
                '') mode=local; host=; break ;;
                lan)
                    ask '服务器的网卡 IPv4 地址。 '
                    if ! valid_ipv4 "$answer"; then printf '%s\n' '请输入有效的网卡 IPv4。' >&2; continue; fi
                    bind_choice=$answer; host=$answer; break ;;
                *) host=$answer ;;
            esac
            if normalize_direct; then break; fi
            printf '%s\n' '可填 IPv4、域名或 http://地址:端口/。HTTP 不支持 https://。' >&2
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

# TLS local checks connect to this server while retaining the certificate name.
nodehub_probe_curl() {
    if [ -n "$probe_resolve" ]; then curl -q --resolve "$probe_resolve" "$@"
    else curl -q "$@"; fi
}
probe_local() {
    case "$entry" in
        tls) probe_resolve="$host:$port:127.0.0.1"
             if probe "$origin" local; then probe_resolve=; return 0; fi
             probe_resolve=; return 1 ;;
        *) local_ip=${bind:-$previous_bind}
           if [ "$local_ip" = 0.0.0.0 ]; then local_ip=127.0.0.1; fi
           probe "http://$local_ip:$port" local ;;
    esac
}
# A parking page can return HTTP 200 for every path. Require both the
# application's health marker and its actual login page on the same origin.
probe() {
    probe_rc=0
    probe_error='无法连接或证书校验失败'
    code=$(nodehub_probe_curl -q --noproxy '*' --proto "=${1%%:*}" --silent --connect-timeout 4 --max-time 7 \
        --max-filesize 65536 --output /dev/null --dump-header "$work/headers" --write-out '%{http_code}' "$1/healthz" 2>"$work/curl-error") || { probe_rc=$?; return 1; }
    probe_error="健康检查返回 HTTP $code，未确认是 NodeHub"
    [ "$code" = 200 ] || return 1
    probe_error='网站可达，但未返回 NodeHub 的版本标记，可能是占位页或其他网站'
    LC_ALL=C awk -v version="${expected_version:-$version}" '
        { sub(/\r$/, "") }
        tolower($1) == "x-nodehub-version:" && NF == 2 && $2 == version { found=1 }
        END { exit !found }
    ' "$work/headers" || return 1
    marker=$(LC_ALL=C awk '{sub(/\r$/, "")} tolower($1)=="x-nodehub-instance:" && NF==2 {print $2}' "$work/headers")
    if [ "${2:-}" = local ] || [ "$1" = "http://127.0.0.1:$port" ]; then
        case "${expected_version:-$version}" in
            0.1.1|0.1.2|0.1.3) : ;;
            *) printf '%s\n' "$marker" | grep -Eq '^[0-9a-f]{32}$' || return 1 ;;
        esac
        instance=$marker
    else
        probe_error='域名与服务器本机的 NodeHub 实例标记不匹配，请检查反代目标'
        [ -n "$instance" ] && [ "$marker" = "$instance" ] || return 1
    fi
    probe_error='首页未返回 NodeHub 登录页面，请核对反代的根路径'
    code=$(nodehub_probe_curl -q --noproxy '*' --proto "=${1%%:*}" --silent --connect-timeout 4 --max-time 7 \
        --max-filesize 262144 --output "$work/index" --write-out '%{http_code}' "$1/") || return 1
    [ "$code" = 200 ] && grep -Fq '<title>NodeHub' "$work/index"
}
explain_failure() {
    case "${probe_rc:-0}" in
        6) printf '%s\n' '诊断结果  域名无法解析。请核对 DNS 的 A / AAAA 记录。' >&2 ;;
        7) printf '%s\n' '诊断结果  目标端口没有接受连接。检查反代监听端口、Docker 映射和安全组。' >&2 ;;
        28) printf '%s\n' '诊断结果  连接超时。检查云安全组、服务器防火墙和 NAT 端口转发。' >&2 ;;
        35|52|56) printf '%s\n' '诊断结果  TLS 握手失败或连接被关闭。该端口可能未配置 HTTPS，请核对协议和监听服务。' >&2 ;;
        60) printf '%s\n' '诊断结果  HTTPS 证书不受信任或域名不匹配。请配置有效证书，不要跳过验证。' >&2 ;;
        *) printf '诊断结果  %s。\n' "$probe_error" >&2 ;;
    esac
    printf '%s\n' '本机服务通过检查，仅代表服务器上的 NodeHub 可运行。公网入口还需要独立验证。' >&2
}

report_entry() {
    case "$1" in
        ip|direct)
            printf '\n管理面板  %s/\n' "$origin"
            printf '本机端口已验证。请在可信网络打开，确认安全组仅允许你的来源访问 TCP %s。\n' "$port" ;;
        domain|funnel|tls)
            if probe "$origin"; then
                printf '服务器已通过 HTTPS 验证，在浏览器打开 %s/\n' "$origin"
                printf '%s\n' '请再从外部网络确认可达。'
            else
                printf '\nHTTPS 网站尚未就绪。%s。\n' "$probe_error" >&2
                explain_failure
                printf '待核对地址  %s/\n请勿在未确认的网站输入密码或初始化密钥。\n' "$origin" >&2
                if [ "$1" = domain ]; then
                    printf '请将 %s 解析到服务器，核对 HTTPS 证书和反代端口 %s。\n' "$host" "$https_port" >&2
                    printf '同机反代上游  http://127.0.0.1:%s  保留原始 Host 和端口。\n' "$port" >&2
                    printf '%s\n' '若反代在 Docker 内，127.0.0.1 指向反代容器本身。请使用共享网络和 nodehub:8787。' \
                        '没有 HTTPS 反代时，打开菜单选 c → 1 改为受限 HTTP 直连、c → 3 配置独立 HTTPS，或 c → 4 使用 Funnel。' \
                        '修改入口保留账号和节点，无需重装。' >&2
                elif [ "$1" = tls ]; then
                    if { [ "${acme:-$previous_acme}" = cloudflare ] || [ "${acme:-$previous_acme}" = cloudflare-device ]; } && ! cloudflare_port_supported "$port"; then cloudflare_port_hint "$port"; fi
                    printf '独立 HTTPS 监听 TCP %s。请核对域名解析和入站规则，选 e 检查证书、续期和热加载。\n' "$port" >&2
                else
                    printf '%s\n' '请检查 tailscale funnel status、DNS 和设备授权。' >&2
                fi
                return 2
            fi ;;
        local) printf '仅服务器本机可打开 %s/\n' "$origin" ;;
        *) printf '%s\n' '尚未保存管理网址，选 c 设置浏览器入口。' ;;
    esac
}
# Retire only exact official copies from prior installations. Do this only
# after the replacement is healthy. Never follow or replace a custom link.
retire_installer() {
    old=$1
    [ -f "$old" ] && [ ! -L "$old" ] && [ -f "$manager" ] || return 0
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
        install-online.sh:0d4fd968fd59d85768c5050b2f6e24a8fbfccb5e28fca05e7e7583986d2e46cb) ;;
        install.sh:5e751c5543a1f4890197d9891bde65539842d65e4f85ce121ba7bfb4cd41863a) ;;
        install-online.sh:ac5c69e7d7021b8347ffcd416a61dce89ba1c11f88c4bf444eac0a262eaf41db|install.sh:8695a67021a16e836d944d727986640b8d36d9bc83e51e19457e264203c9739a) ;;
        install-online.sh:17c6275231dfe282aaba34875831dac6e238957014de7c45463abea07a8a5100|install.sh:a382703c3a476f2ffa9a964037430a08cfdea8bc88e00d724351ff538979c343) ;;
        install-online.sh:6df03cfa3f7d14d7923ee82c3268f655d142d892d4f846fedf9fc74630992d0d|install.sh:877bd19563ca8b29e33c3ef30fc7e828abc227b3bd6594203dd62d1185c1154a) ;;
        *) return 0 ;;
    esac
    cp -p "$old" "$backup/$old" && ln -s "$manager" "$work/$old" &&
        [ ! -L "$old" ] && [ "$(sha256sum "$old")" = "$digest" ] &&
        mv -f "$work/$old" "$old" || return 1
    printf '已将 %s 切换到新菜单，原脚本已备份。\n' "$old"
}
# Persist a manager independently of the downloaded installer.
shell_quote() { printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"; }
shortcut() {
    manager=$PWD/.nodehub-manager.sh
    case "$manager" in *'
'*) return 1 ;; esac
    if [ "$launcher" != "$manager" ]; then
        [ ! -L "$manager" ] || return 1
        if [ -e "$manager" ]; then
            [ -f "$manager" ] && grep -Fqx '# Install or upgrade one NodeHub instance on a Linux server with local Docker.' "$manager" || return 1
        fi
        temp=$(mktemp ./.nodehub-manager.XXXXXXXX) || return 1
        sed 's/^offline=true$/offline=false/' "$launcher" > "$temp" && chmod 700 "$temp" && mv -f "$temp" "$manager" || { rm -f "$temp"; return 1; }
    fi
    if [ "$(id -u)" = 0 ]; then bin_dir=/usr/local/bin; else bin_dir=$HOME/.local/bin; fi
    case ":$PATH:" in *":$bin_dir:"*) ;; *) return 1 ;; esac
    mkdir -p "$bin_dir" && [ -w "$bin_dir" ] || return 1
    command_text=$(printf '%s\n' '#!/bin/sh' '# nodehub-managed-launcher-v1' "exec sh $(shell_quote "$manager") $(shell_quote "$PWD") \"\$@\"")
    for name in nh nhub; do
        target=$bin_dir/$name
        if [ -f "$target" ] && [ ! -L "$target" ] && [ "$(cat "$target")" = "$command_text" ]; then
            printf '管理命令  %s（网址、诊断、升级、换端口）\n' "$name"
            return 0
        fi
        # Migrate only the exact launcher emitted by the previous installer.
        legacy_text=$(printf '%s\n' '#!/bin/sh' 'exec sh "$HOME/nodehub.sh" "$@"')
        if [ -f "$target" ] && [ ! -L "$target" ] && [ "$(cat "$target")" = "$legacy_text" ] &&
            [ -f "$HOME/nodehub.sh" ] && grep -Fqx '# Install or upgrade one NodeHub instance on a Linux server with local Docker.' "$HOME/nodehub.sh"; then
            saved_launcher=$(mktemp ./.nodehub-launcher-backup.XXXXXXXX) || return 1
            cp -p "$target" "$saved_launcher" || return 1
            temp=$(mktemp "$bin_dir/.nodehub-launch.XXXXXXXX") || return 1
            printf '%s\n' "$command_text" > "$temp"
            chmod 755 "$temp"
            [ ! -L "$target" ] && [ "$(cat "$target")" = "$legacy_text" ] && mv -f "$temp" "$target" || { rm -f "$temp"; return 1; }
            printf '已更新旧快捷命令  %s（网址、诊断、升级、换端口）\n' "$name"
            return 0
        fi
        if [ -e "$target" ] || [ -L "$target" ] || command -v "$name" >/dev/null 2>&1; then continue; fi
        temp=$(mktemp "$bin_dir/.nodehub-launch.XXXXXXXX") || return 1
        printf '%s\n' "$command_text" > "$temp"
        chmod 755 "$temp"
        if ln "$temp" "$target"; then
            rm -f "$temp"
            printf '管理命令  %s（网址、诊断、升级、换端口）\n' "$name"
            return 0
        fi
        rm -f "$temp"
    done
    return 1
}
latest_update() {
    [ "$offline" = false ] || fail '离线升级请运行新版离线包并选 u。'
    [ "$existing" = true ] || fail '首次安装请先选择访问方式。'
    update_dir=$(mktemp -d)
    trap 'rm -rf "$update_dir"' EXIT
    printf '%s\n' '正在检查 GitHub 最新正式版，原服务继续运行。'
    latest_url=$(curl -q --fail --silent --show-error --location --proto '=https' --proto-redir '=https' \
        --connect-timeout 10 --max-time 45 --output /dev/null --write-out '%{url_effective}' \
        https://github.com/mini3535/nodehub/releases/latest) || fail '无法检查最新版本。原服务未变更。'
    tag=${latest_url##*/}
    printf '%s\n' "$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || fail '无法识别正式版本。原服务未变更。'
    release_url="https://github.com/mini3535/nodehub/releases/download/$tag"
    for update_file in install-online.sh SHA256SUMS; do
        curl -q --fail --silent --show-error --location --proto '=https' --proto-redir '=https' \
            --connect-timeout 10 --max-time 60 --retry 2 --output "$update_dir/$update_file" "$release_url/$update_file" || fail '升级文件下载失败。原服务未变更。'
    done
    (cd "$update_dir" && awk '$2=="install-online.sh" {print; n++} END {if(n!=1) exit 1}' SHA256SUMS > installer.sha &&
        sha256sum -c installer.sha >/dev/null) || fail '升级脚本校验失败。原服务未变更。'
    [ "$(sed -n 's/^version=//p' "$update_dir/install-online.sh")" = "${tag#v}" ] || fail '升级版本不匹配。原服务未变更。'
    sh -n "$update_dir/install-online.sh" || fail '升级脚本不完整。原服务未变更。'
    printf '最新正式版  %s。沿用原入口和数据卷。\n' "$tag"
    sh "$update_dir/install-online.sh" "$PWD" --upgrade
}

manage() {
    [ -n "$containers" ] || fail '未找到已安装的 NodeHub 容器。'
    case "$action" in
        p) proxy_guide; exit 0 ;;
        e) certificate_command; exit 0 ;;
        n) shortcut || fail '快捷命令已占用或目录不在 PATH，请使用原管理脚本。'; exit 0 ;;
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
    if ! nodehub_docker exec "$containers" /nodehub -healthcheck; then
        if [ -n "$previous_acme" ]; then
            nodehub_docker exec "$containers" /nodehub -cert-action status || :
            fail 'HTTPS 尚未就绪。运行 nh --cert logs 查看失败原因，修复后选 e 检查或更换验证方式。'
        fi
        fail '容器健康检查失败，请查看日志。'
    fi
    version=$(nodehub_docker exec "$containers" /nodehub -version | awk 'NR==1 && $1=="NodeHub" {print $2}')
    [ -n "$version" ] || fail '无法读取运行版本。'
    previous_origin
    https_port=$previous_https
    work=$(mktemp -d)
    trap 'rm -rf "$work"' EXIT
    entry=$previous_mode
    if ! probe_local; then
        printf '本机端口检查失败。%s。\n' "$probe_error" >&2
        printf '%s\n' '请检查 Docker 日志、容器健康状态和端口映射。公网 DNS 或反代尚未检查。' >&2
        exit 1
    fi
    printf 'NodeHub v%s 正在运行。\n' "$version"
    if [ "$previous_mode" = tls ] && grep -q '^      ACME_METHOD:' "$manifest"; then nodehub_docker exec "$containers" /nodehub -cert-action status || :; fi
    if [ "$action" = d ]; then
        printf '%s\n' '本机健康检查与登录页已通过。继续检查保存的浏览器入口。'
        case "$previous_mode" in
            domain) printf '%s\n' '若现有反代在容器内，请将其加入 nodehub_default 网络，上游填写 http://nodehub:8787。'
                printf '%s\n' '可由服务器面板添加网络，或执行 docker network connect nodehub_default <反代容器名>。' ;;
            tls) printf '独立 HTTPS 由 NodeHub 直接提供，浏览器和发布端口均为 TCP %s。\n' "$port" ;;
            ip|direct) printf '请在云安全组和服务器防火墙核对 TCP %s，HTTP 仅供可信网络。\n' "$port" ;;
        esac
    fi
    report_entry "$previous_mode"
    exit 0
}
load_entry
own_challenge=
if [ "$was_running" = true ] && [ -f "$manifest" ]; then
    if grep -Fqx '      - "0.0.0.0:80:9080"' "$manifest"; then own_challenge=80; fi
    if grep -Fqx '      - "0.0.0.0:443:9443"' "$manifest"; then own_challenge=443; fi
fi
if [ -n "$containers" ]; then shortcut >/dev/null || :; fi
if [ "$existing" = true ]; then
    if [ "$upgrade" = false ] && [ "$reconfigure" = false ] && [ -n "$mode" ]; then
        fail '发现已有 NodeHub。修改入口请加 --reconfigure，升级包请加 --upgrade。'
    fi
elif [ "$reconfigure" = true ] || [ "$update" = true ]; then
    fail '没有发现已有 NodeHub。请先完成安装。'
elif [ "$upgrade" = true ]; then
    fail '没有发现已有 NodeHub，请核对项目名称。首次部署请去掉 --upgrade。'
fi
if [ -n "$action" ]; then manage; fi
read_ports
if [ -z "$mode" ] && [ "$upgrade" = false ] && [ "$update" = false ] && [ "$reconfigure" = false ] && [ -t 0 ]; then
    access_menu
    if [ -n "$action" ]; then manage; fi
elif [ -z "$mode" ] && [ "$upgrade" = true ]; then
    [ "$found" = true ] || [ -n "$containers" ] || fail '已有资源但缺少原配置，请指定 --upgrade 和访问方式。'
    mode=keep
fi
if [ "$update" = true ]; then latest_update; exit $?; fi
# Restore only the previous access settings. Keep the installed image and
# subscription base, and apply the usual validation and rollback path.
if [ "$restore_entry" = true ]; then
    [ -f .nodehub-last-entry ] && [ ! -L .nodehub-last-entry ] || fail '尚无可恢复的入口备份。'
    IFS=' ' read -r backup_id backup_digest < .nodehub-last-entry || fail '入口备份记录无效。'
    printf '%s\n' "$backup_id" | grep -Eq '^[.]nodehub-backup[.][A-Za-z0-9]{8}$' || fail '入口备份目录无效。'
    settings_file=$backup_id/.env
    [ ! -L "$backup_id" ] && [ ! -L "$settings_file" ] && [ -f "$settings_file" ] || fail '原入口备份已移动。'
    saved_digest=$(sha256sum "$settings_file")
    [ "${saved_digest%% *}" = "$backup_digest" ] || fail '备份已变更，取消恢复。'
    load_entry
    mode=$previous_mode; host=$previous_host; port=$previous_port; port_set=true
    case "$mode" in
        domain|tls) https_port=$previous_https; https_set=true; tls_dir=$previous_tls_dir
            acme=$previous_acme; email=$previous_email ;;
        direct|ip) bind_choice=$previous_bind ;;
        local) : ;;
        funnel) funnel_port=$previous_https ;;
        *) fail '备份中没有已知的入口。' ;;
    esac
    previous_origin
    printf '准备恢复  %s/\n' "$origin"
    if [ "$interactive" = true ]; then confirm '请确认恢复上次访问设置。'; fi
    settings_file=.env
    load_entry
fi
if [ "$reconfigure" = true ]; then
    [ -n "$containers" ] || fail '修改入口需要已有容器。请先恢复原服务。'
    installed_version=$(nodehub_docker exec "$containers" /nodehub -version | awk 'NR==1 && $1=="NodeHub" {print $2}')
    [ -n "$installed_version" ] || fail '无法读取已安装版本。请先启动服务。'
    expected_version=$installed_version
    if [ -z "$mode" ]; then mode=keep; fi
fi
[ -n "$mode" ] || fail '请在交互终端打开菜单。非交互安装请指定访问方式，升级请传入 --upgrade。'
if [ "$existing" = true ]; then
    if [ -n "$named" ]; then
        if [ "$reconfigure" = true ]; then printf '仅修改访问配置，保留应用 v%s 和原数据卷。\n' "$installed_version";
        else printf '%s\n' '发现已有 NodeHub，将在原项目升级，保留原数据卷。'; fi
    else
        printf '%s\n' '只找到原清单或网络，没有找到原数据卷。继续会新建空数据卷。' >&2
        if [ "$interactive" = true ]; then confirm '请确认原数据位置。'
        else [ "$upgrade" = true ] && [ "$mode" != keep ] || fail '请确认原数据位置。要新建数据卷，请同时指定 --upgrade 和访问方式。'
        fi
    fi
fi
if [ "$previous_mode" = tls ] && [ -z "$tls_cert_source$tls_key_source$acme" ] && [ "$restore_entry" = false ] &&
    { [ "$mode" = keep ] || { [ "$mode" = tls ] && [ "$host" = "$previous_host" ]; }; }; then
    acme=$previous_acme; email=$previous_email; tls_dir=$previous_tls_dir
fi
if [ -n "$acme" ]; then
    if [ "$mode" = keep ]; then host=$previous_host; fi
    valid_domain "$host" && valid_email "$email" || fail '自动申请需要公网域名和邮箱。'
    case "$host" in *.local|*.localhost|*.internal|*.home.arpa) fail '自动申请需要公网域名。' ;; esac
    if [ "$acme" = cloudflare-device ] && [ "$reconfigure" = true ]; then
        printf '%s\n' "$installed_version" | awk -F. '$1==0 && $2==1 && $3>=16 {ok=1} END {exit !ok}' || fail '浏览器授权需要 v0.1.16 或更新镜像，请先运行 nh --update。'
    fi
    if [ "$reconfigure" = true ]; then
        printf '%s\n' "$installed_version" | awk -F. '$1==0 && $2==1 && $3>=13 {ok=1} END {exit !ok}' || fail '自动证书需要 v0.1.13 或更新版本，请先选 u 升级。'
    fi
    case "$acme" in http) challenge_port=80 ;; tls) challenge_port=443 ;; esac
fi
check_challenge_port() {
    if [ -n "$challenge_port" ] && port_taken "$challenge_port"; then
        fail "验证端口 $challenge_port 已被占用。可选 DNS 验证、自备证书或已有反代，原服务未变更。"
    fi
}
check_challenge_port
{ [ "$mode" = domain ] || [ "$mode" = tls ]; } || [ "$https_set" = false ] || fail '--https-port 只能配合 --domain 或 --tls 使用。'
if [ "$mode" = tls ]; then
    if [ "$https_set" = true ]; then
        [ "$port_set" = false ] || [ "$port" = "$https_port" ] || fail '独立 HTTPS 网址端口与 --port 冲突。'
        port=$https_port
        port_set=true
    elif [ "$previous_mode" != tls ] && [ "$port_set" = false ]; then
        port=18443
        if [ -n "$acme" ] && ! port_taken 443; then port=443; fi
    fi
fi
valid_port "$https_port" || fail '浏览器 HTTPS 端口必须为 1 到 65535 的整数。'
choose_port
if { [ "$acme" = cloudflare ] || [ "$acme" = cloudflare-device ]; } && { [ "$mode" = tls ] || [ "$port_only" = true ]; } && [ "$restore_entry" = false ]; then
    review_cloudflare_port
fi
if [ "$mode" = tls ]; then https_port=$port; fi
if [ "$mode" = keep ] && [ "$port" != "$previous_port" ]; then
    case "$previous_mode" in
        direct|ip)
            printf '明文 HTTP 将改用端口 %s，请确认已限制新端口来源。\n' "$port" >&2
            [ "$ip_confirmed" = true ] || confirm '请确认新端口的网络限制，非交互时传入 --confirm-ip。'
            ip_confirmed=false ;;
    esac
fi
[ -z "$tls_cert_source$tls_key_source" ] || [ "$mode" = tls ] || { [ "$mode" = keep ] && [ "$previous_mode" = tls ]; } || fail '证书文件只能配合独立 HTTPS 使用。'
if { [ "$mode" = tls ] || { [ "$mode" = keep ] && [ "$previous_mode" = tls ]; }; } && [ "$reconfigure" = true ]; then
    printf '%s\n' "$installed_version" | awk -F. '$1==0 && $2==1 && $3>=12 {ok=1} END {exit !ok}' || fail '当前应用尚不支持独立 HTTPS。请先选 u 升级，或使用新版包的 --upgrade --tls。原服务未变更。'
fi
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
{ [ "$mode" = ip ] || [ "$mode" = direct ]; } || [ "$ip_confirmed" = false ] || fail '--confirm-ip 只能用于 --ip 或 --direct。'
bind=127.0.0.1
secure=false
origin="http://127.0.0.1:$port"
case "$mode" in
    keep)
        bind=$previous_bind
        secure=$previous_secure
        https_port=$previous_https
        if [ "$previous_mode" = tls ]; then https_port=$port; fi
        previous_origin
        if [ "$previous_mode" = tls ]; then https_origin "$port"; fi ;;
    ip|direct)
        if [ "$mode" = ip ]; then valid_ipv4 "$host" || fail '请输入服务器可访问的 IPv4 地址。'
        else valid_ipv4 "$host" || valid_domain "$host" || fail '请输入服务器可访问的 IPv4 或域名。'; fi
        bind=${bind_choice:-0.0.0.0}
        printf '%s\n' "明文 HTTP 会监听 $bind。请先在云防火墙或可信网络限制端口 $port 的来源。" >&2
        [ "$ip_confirmed" = true ] || confirm '请先限制网络来源，再传入 --confirm-ip。'
        origin="http://$host:$port" ;;
    tls)
        valid_domain "$host" || valid_ipv4 "$host" || fail '请输入证书对应的 HTTPS 域名或 IPv4。'
        bind=0.0.0.0
        secure=true
        https_origin "$port"
        if [ -z "$tls_cert_source$tls_key_source$acme$tls_dir" ]; then
            [ "$previous_mode" = tls ] && [ "$host" = "$previous_host" ] || fail '请用 --tls-cert 和 --tls-key 提供证书和私钥。'
        fi ;;
    domain)
        valid_domain "$host" || fail '请输入有效的 HTTPS 域名。'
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

printf '\n浏览器地址  %s/\n' "$origin"
if [ "$mode" = domain ]; then
    printf '反代上游  http://127.0.0.1:%s（仅宿主机反代）\n' "$port"
    printf '%s\n' '容器反代上游  http://nodehub:8787，须加入 nodehub_default 网络。'
fi
if [ "$reconfigure" = true ]; then printf '本次操作  修改入口，应用保持 v%s。\n' "$installed_version"; fi
umask 077
cleanup() {
    if [ "$rollback" = true ]; then
        set +e
        printf '%s\n' '操作失败，正在还原原配置。' >&2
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
    # Discard an unused credential copy on failed preflight. A UID-mapped
    # directory may require the service owner to remove it manually.
    if [ -n "$new_tls_dir" ] && [ -d "$new_tls_dir" ] && [ "$(setting NODEHUB_TLS_DIR)" != "$new_tls_dir" ]; then
        rm -rf "$new_tls_dir" 2>/dev/null || printf '未能清理未使用的受限目录 %s。\n' "$new_tls_dir" >&2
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
if [ "$reconfigure" = true ]; then
    original_image=$(nodehub_compose config --images)
    cp "$manifest" "$work/compose.yaml"
    expected=$(sha256sum "$manifest"); expected=${expected%% *}
else
    expected_version=$version
fi
if [ "$reconfigure" = true ]; then
    printf '%s\n' '保持应用版本，准备访问配置所需的镜像。'
elif [ "$offline" = true ]; then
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
# Only the two explicit ACME challenge mappings are supported. A panel on
# 443 handles ALPN itself. DNS and manual mode need no extra listener.
if [ -n "$acme$previous_acme" ]; then
    mapping_line=
    case "$acme" in
        http) mapping_line='      - "0.0.0.0:80:9080"' ;;
        tls) if [ "$port" != 443 ]; then mapping_line='      - "0.0.0.0:443:9443"'; fi ;;
    esac
    awk -v mapping="$mapping_line" '
        $0=="      - \"0.0.0.0:80:9080\"" || $0=="      - \"0.0.0.0:443:9443\"" {next}
        { print }
        $0=="    ports:" && mapping!="" { print mapping }
    ' "$work/compose.yaml" > "$work/ports.yaml"
    official_manifest "$work/ports.yaml" || fail '无法核对域名验证端口配置，未修改服务。'
    mv "$work/ports.yaml" "$work/compose.yaml"
fi
image_suffix=
if [ "$acme" = cloudflare-device ]; then image_suffix=-cloudflare; fi
sed -E "/^    image: /s/(-cloudflare)?$/$image_suffix/" "$work/compose.yaml" > "$work/image.yaml"
official_manifest "$work/image.yaml" || fail '无法核对所选镜像的官方清单，原服务未变更。'
mv "$work/image.yaml" "$work/compose.yaml"
if [ "$acme" = cloudflare-device ] && [ -z "$tls_dir" ]; then
    case "$PWD" in *,*) fail '浏览器授权的项目目录不能包含逗号。' ;; esac
    new_tls_dir=$(mktemp -d ./.nodehub-tls.XXXXXXXX)
    printf 'BROWSER_AUTH=1\n' > "$new_tls_dir/dns.env"
    chmod 600 "$new_tls_dir/dns.env"
    tls_dir=$new_tls_dir
fi
if [ -n "$dns_file" ] || [ "$prompt_dns" = true ]; then
    case "$PWD" in *,*) fail 'DNS 验证的项目目录不能包含逗号。' ;; esac
    new_tls_dir=$(mktemp -d ./.nodehub-tls.XXXXXXXX)
    if [ "$prompt_dns" = true ]; then
        write_dns_credentials > "$new_tls_dir/dns.env"
    else
        cp "$dns_file" "$new_tls_dir/dns.env"
    fi
    chmod 600 "$new_tls_dir/dns.env"
    tls_dir=$new_tls_dir
elif [ -n "$tls_cert_source$tls_key_source" ]; then
    case "$PWD" in *,*) fail '独立 HTTPS 的项目目录不能包含逗号。' ;; esac
    new_tls_dir=$(mktemp -d ./.nodehub-tls.XXXXXXXX)
    cp "$tls_cert_source" "$new_tls_dir/cert.pem"
    cp "$tls_key_source" "$new_tls_dir/key.pem"
    chmod 600 "$new_tls_dir/cert.pem" "$new_tls_dir/key.pem"
    tls_dir=$new_tls_dir
fi
if [ -f .env ]; then
    awk '!/^(NODEHUB_BIND|NODEHUB_PORT|COOKIE_SECURE|NODEHUB_ENTRY|NODEHUB_HOST|NODEHUB_HTTPS_PORT|NODEHUB_TLS_DIR|NODEHUB_TLS_READ_ONLY|TLS_CERT_FILE|TLS_KEY_FILE|TLS_HOSTNAME|ACME_METHOD|ACME_EMAIL)=/' .env > "$work/.env"
else
    echo PUBLIC_BASE_URL= > "$work/.env"
fi
printf 'NODEHUB_BIND=%s\nNODEHUB_PORT=%s\nCOOKIE_SECURE=%s\n' "$bind" "$port" "$secure" >> "$work/.env"
entry=$mode
if [ "$entry" = keep ]; then entry=$previous_mode; fi
case "$entry" in
    ip|direct|local) https_port= ;;
    unknown) host=; https_port= ;;
esac
printf 'NODEHUB_ENTRY=%s\nNODEHUB_HOST=%s\nNODEHUB_HTTPS_PORT=%s\n' "$entry" "$host" "$https_port" >> "$work/.env"
if [ "$acme" = cloudflare-device ]; then printf 'NODEHUB_TLS_READ_ONLY=false\n' >> "$work/.env"; fi
if [ -n "$acme" ]; then
    printf 'ACME_METHOD=%s\nACME_EMAIL=%s\nTLS_HOSTNAME=%s\n' "$acme" "$email" "$host" >> "$work/.env"
    if [ -n "$tls_dir" ]; then printf 'NODEHUB_TLS_DIR=%s\n' "$tls_dir" >> "$work/.env"; fi
elif [ "$entry" = tls ]; then
    printf 'NODEHUB_TLS_DIR=%s\nTLS_CERT_FILE=/tls/cert.pem\nTLS_KEY_FILE=/tls/key.pem\nTLS_HOSTNAME=%s\n' "$tls_dir" "$host" >> "$work/.env"
fi
if [ "$reconfigure" = true ] && [ "$bind" = "$previous_bind" ] && [ "$port" = "$previous_port" ] &&
    [ "$secure" = "$previous_secure" ] && [ "$entry" = "$previous_mode" ] &&
    [ "$host" = "$previous_host" ] && [ "$https_port" = "$previous_https" ] && [ -z "$new_tls_dir" ] &&
    [ "$acme" = "$previous_acme" ] && [ "$email" = "$previous_email" ] && [ "$tls_dir" = "$previous_tls_dir" ] &&
    cmp -s "$manifest" "$work/compose.yaml" && cmp -s .env "$work/.env"; then
    probe_local || fail "本机检查失败。$probe_error。"
    printf '%s\n' '访问配置没有变化，保持当前容器运行。'
    report_entry "$entry"
    exit 0
fi
# Validate configuration and stage the image before changing live files.
(
    cd "$work"
    manifest=compose.yaml
    nodehub_compose config --quiet
    configured_image=$(nodehub_compose config --images)
    if [ "$reconfigure" = true ] && [ "$configured_image" = "$original_image" ]; then
        running_image=$(nodehub_docker inspect -f '{{.Image}}' "$containers")
        configured_image=$(nodehub_compose config --images)
        local_image=$(nodehub_docker image inspect --format '{{.Id}}' "$configured_image")
        [ -n "$running_image" ] && [ "$running_image" = "$local_image" ] || fail '本地镜像标签已变化。原服务未变更，请先核对镜像。'
    elif [ "$offline" = true ]; then
        image="nodehub-v$version-linux-${platform#linux/}$image_suffix.docker.tar.gz"
        [ -f "$bundle/$image" ] || fail '离线包缺少所需镜像，请下载完整新版 Docker 包。'
        (cd "$bundle" && awk -v file="$image" '$2==file {n++} END {exit n!=1}' SHA256SUMS &&
            sha256sum -c SHA256SUMS >/dev/null) || fail '离线镜像校验失败，原服务未变更。'
        nodehub_docker load -i "$bundle/$image" || fail '本地镜像载入失败。原服务未变更。'
        [ "$(nodehub_docker image inspect --format '{{.Os}}/{{.Architecture}}' "nodehub:$version$image_suffix")" = "$platform" ] || fail '离线镜像与服务器架构不符。'
    else
        nodehub_compose pull || fail '拉取失败。原服务未变更，请检查 GHCR 连通性后重试。'
    fi
)
if [ "$entry" = tls ]; then
    tls_image=$(cd "$work" && manifest=compose.yaml && nodehub_compose config --images)
    if [ -n "$acme" ]; then
        grep -q '^      ACME_METHOD:' "$work/compose.yaml" || fail '当前清单不支持自动 HTTPS，请先升级。'
        case "$acme" in
            http|tls) printf '使用 %s 验证，请保持公网 TCP %s 直达本机。\n' "$acme" "$challenge_port" ;;
            *)
                [ -n "$tls_dir" ] && [ -d "$tls_dir" ] && [ ! -L "$tls_dir" ] || fail 'DNS 凭据目录不存在，原服务未变更。'
                if [ -n "$new_tls_dir" ]; then
                    nodehub_docker run --rm --pull never --network none --read-only --cap-drop ALL --cap-add CHOWN --cap-add FOWNER --cap-add DAC_OVERRIDE \
                        --security-opt no-new-privileges:true --user 0:0 --mount "type=bind,src=$PWD/$tls_dir,dst=/tls" \
                        --env "TLS_HOSTNAME=$host" "$tls_image" -prepare-dns "$acme" || fail 'DNS 凭据格式或权限有误，原服务未变更。'
                fi
                nodehub_docker run --rm --pull never --network none --read-only --cap-drop ALL \
                    --security-opt no-new-privileges:true --user 10001:10001 --mount "type=bind,src=$PWD/$tls_dir,dst=/tls,readonly" \
                    --env "TLS_HOSTNAME=$host" "$tls_image" -check-dns "$acme" || fail '服务无法读取 DNS 凭据。请检查文件格式、权限和所有者，原服务未变更。'
                if [ "$acme" = cloudflare-device ] && [ -n "$new_tls_dir" ]; then
                    printf '%s\n' '打开下方 Cloudflare 官方链接，确认设备代码并授权。无需创建令牌或回到终端粘贴。' \
                        '仅请求区域读取、DNS 编辑和续期所需的离线访问。授权范围请在官方页面核对。'
                    nodehub_docker run --rm --pull never --read-only --cap-drop ALL \
                        --security-opt no-new-privileges:true --user 10001:10001 \
                        --tmpfs /tmp:size=16m,mode=1777 --mount "type=bind,src=$PWD/$tls_dir,dst=/tls" \
                        "$tls_image" -cloudflare-login -tls-name "$host" || fail '浏览器授权未完成，原服务未变更。'
                fi
                printf '使用 %s DNS 验证，无需额外开放 80 和 443。\n' "$acme" ;;
        esac
    else
        [ -n "$tls_dir" ] && [ -d "$tls_dir" ] && [ ! -L "$tls_dir" ] || fail '证书目录不存在，原服务未变更。'
        printf '%s\n' '正在校验证书链、私钥、域名和有效期。证书文件仅保存在当前服务器。'
        tls_check=--check-tls
        tls_user=10001:10001
        tls_mount="type=bind,src=$PWD/$tls_dir,dst=/tls,readonly"
        if [ -n "$new_tls_dir" ]; then tls_check=--prepare-tls; tls_user=0:0; tls_mount="type=bind,src=$PWD/$tls_dir,dst=/tls"; fi
        nodehub_docker run --rm --pull never --network none --read-only --cap-drop ALL --cap-add CHOWN --cap-add FOWNER --cap-add DAC_OVERRIDE \
            --security-opt no-new-privileges:true --user "$tls_user" --mount "$tls_mount" "$tls_image" \
            "$tls_check" -tls-cert /tls/cert.pem -tls-key /tls/key.pem -tls-name "$host" || fail '证书检查失败。原服务未变更，请核对文件、域名、有效期和证书链。'
    fi
fi
inspect_project
[ "$identity" = "$initial" ] || fail '部署状态已变化，请重新运行。'
check_files
read_ports
check_port || fail '端口占用情况已变化，请重新选择。'
check_challenge_port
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
start_wait=90
if [ -n "$acme" ]; then
    start_wait=360
    printf '%s\n' '正在等待 HTTPS 就绪。首次验证和签发可能需要几分钟，失败时不会改用 HTTP。'
fi
if ! nodehub_compose up -d --wait --wait-timeout "$start_wait" --no-build --pull never ||
    ! nodehub_compose exec -T nodehub /nodehub -healthcheck; then
    if [ -n "$acme" ]; then
        nodehub_compose logs --tail 40 nodehub 2>&1 | grep 'HTTPS ' >&2 || :
        if [ "$existing" = false ]; then
            shortcut || :
            printf '%s\n' '首次签发尚未完成。容器运行时会自动重试。用 nh --cert logs 查看原因，选 e 更换验证方式，或选 c 更换入口。' >&2
        fi
    fi
    fail 'NodeHub 未通过启动检查。请在项目目录检查 docker compose ps 和 docker compose logs。'
fi
published=$(nodehub_compose port nodehub 8787)
[ "$published" = "$bind:$port" ] || fail "实际端口映射为 $published，与期望的 $bind:$port 不同。没有配置公网入口。"
probe_local || fail "服务器本机端口 $port 验证失败。$probe_error。"
rollback=false
if [ -n "$backup" ] && [ -f "$backup/.env" ] && [ "$previous_mode" != unknown ] &&
    { [ "$entry" != "$previous_mode" ] || [ "$host" != "$previous_host" ] || [ "$port" != "$previous_port" ] ||
      [ "$bind" != "$previous_bind" ] || [ "$https_port" != "$previous_https" ] || [ "$tls_dir" != "$previous_tls_dir" ] ||
      [ "$acme" != "$previous_acme" ] || [ "$email" != "$previous_email" ]; }; then
    saved_digest=$(sha256sum "$backup/.env")
    printf '%s %s\n' "${backup#./}" "${saved_digest%% *}" > "$work/last-entry"
    mv -f "$work/last-entry" .nodehub-last-entry
    printf '%s\n' '可通过 nh → v 恢复上次入口，应用版本和数据保持不变。'
fi
if ! shortcut; then
    printf '快捷命令未安装。可用 sh %s %s 打开菜单。\n' "$(shell_quote "$PWD/.nodehub-manager.sh")" "$(shell_quote "$PWD")"
fi
printf '\nNodeHub 已启动。宿主机端口映射为 %s\n' "$published"
if [ -n "$backup" ]; then
    for old_file in install-online.sh install.sh; do
        retire_installer "$old_file" || printf '未能切换 %s，请使用 %s。\n' "$old_file" "$launcher" >&2
    done
fi
if [ -n "$named" ]; then
    if [ "$reconfigure" = true ]; then printf '%s\n' '访问配置已更新。账号、节点和应用版本保留。'
    else printf '%s\n' '升级完成。已有管理员请直接使用原密码登录。'; fi
fi
printf '项目目录  %s\n' "$PWD"
printf '%s\n' '关闭终端后服务继续运行。日常请用浏览器收藏的网址打开。'

if [ -n "$named" ] && { [ "$entry" != "$previous_mode" ] || [ "$host" != "$previous_host" ] || [ "$previous_https" != "$https_port" ] ||
    { [ "$previous_port" != "$port" ] && [ "$entry" != domain ] && [ "$entry" != funnel ]; }; }; then
    printf '%s\n' '若订阅也使用旧入口，请同步更新客户端中的域名或端口，保留原订阅路径。'
fi
if [ "$entry" = domain ]; then printf '%s\n' '使用 nh --proxy 查看适配此域名和端口的 Nginx、Caddy 与宝塔配置。'; fi
if [ "$entry" = tls ] && [ "$expected_version" = "$version" ]; then
    printf '%s\n' '选 e 管理证书和查看到期时间，nh --cert check 可立即检查。'
    nodehub_compose exec -T nodehub /nodehub -cert-action status || :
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

#!/bin/sh
# Smoke test for an isolated Linux AMD64 CI runner with an empty Docker store.
set -eu
cd "$1"
version=$2
test "${GITHUB_ACTIONS:-}" = true || { echo 'Run only on a disposable GitHub-hosted runner.' >&2; exit 1; }
work=$(mktemp -d)
image="nodehub:$version"
registry="ghcr.io/mini3535/nodehub:$version"
old_registry=ghcr.io/mini3535/nodehub:0.1.1
export COMPOSE_PROJECT_NAME="nodehub-test-$$"
bundle="$work/nodehub-v$version-docker"
export COMPOSE_FILE="$bundle/compose.yaml"
caddy_pid=
nodehub_cleanup() {
    if [ -n "$caddy_pid" ]; then kill "$caddy_pid" 2>/dev/null || true; wait "$caddy_pid" 2>/dev/null || true; fi
    if [ -f "$COMPOSE_FILE" ]; then docker compose down --volumes || true; fi
    rm -rf "$work"
}
trap nodehub_cleanup EXIT
for arch in arm64 amd64; do
    docker load -i "nodehub-v$version-linux-$arch.docker.tar.gz"
    test "$(docker image inspect "$image" --format '{{.Os}}/{{.Architecture}} {{.Config.User}}')" = "linux/$arch 10001:10001"
    cid=$(docker create --platform "linux/$arch" "$image" -version)
    docker cp "$cid:/nodehub" "$work/app-$arch"
    docker rm "$cid"
    tar -xOzf "nodehub-v$version-linux-$arch.tar.gz" "nodehub-v$version-linux-$arch/nodehub" | cmp - "$work/app-$arch"
    if [ "$arch" = arm64 ]; then docker image rm "$image"; fi
done
unzip -q "nodehub-v$version-docker.zip" -d "$work"
install_output="$work/install.log"
nodehub_http() { curl --noproxy '*' --fail --silent --show-error --max-time 10 "$@"; }
nodehub_install() {
    if ! sh "$bundle/install.sh" "$@" >"$install_output" 2>&1; then
        cat "$install_output" >&2
        exit 1
    fi
}
nodehub_reject_install() {
    if sh "$bundle/install.sh" "$@" >"$install_output" 2>&1; then
        echo 'Installer unexpectedly accepted these arguments or an existing deployment.' >&2
        exit 1
    fi
}
nodehub_reject_install --ip 256.0.0.1
nodehub_reject_install --ip 127.0.0.1
nodehub_reject_install --domain https://panel.example.org
nodehub_reject_install --domain '-panel.example.org'
nodehub_reject_install --port 65536
nodehub_reject_install --port 0
nodehub_reject_install --ip 192.0.2.10 --domain panel.example.org
test ! -e "$bundle/.env"
printf '%s\n' 'NODEHUB_PORT=18886' >"$bundle/.env"
nodehub_reject_install --ip 192.0.2.10
grep -q '已有 .env' "$install_output"
grep -qx 'NODEHUB_PORT=18886' "$bundle/.env"
rm "$bundle/.env"

host_ip=$(ip -4 route get 192.0.2.1 | awk '{for (i=1; i<NF; i++) if ($i=="src") {print $(i+1); exit}}')
test -n "$host_ip"
nodehub_install
cat "$install_output"
grep -q 'http://127.0.0.1:8787/' "$install_output"
published=$(docker compose port nodehub 8787)
printf 'Default publish result: %s\n' "$published"
test "$published" = '127.0.0.1:8787'
nodehub_http http://127.0.0.1:8787/healthz >/dev/null
if nodehub_http "http://$host_ip:8787/healthz" 2>/dev/null; then
    echo 'Default loopback binding is exposed on the primary interface.' >&2
    exit 1
fi
nodehub_reject_install --port 18001
cat "$install_output"
grep -q '已有同名' "$install_output"
test ! -e "$bundle/.env"
docker compose down
nodehub_reject_install --port 18001
cat "$install_output"
grep -q '已有同名' "$install_output"
test ! -e "$bundle/.env"
docker compose down --volumes
printf '%s\n' 'Default bind, validation and protection of an existing container or volume passed.'

nodehub_install --ip "$host_ip" --port 18787
grep -Fq "http://$host_ip:18787/" "$install_output"
origin="http://$host_ip:18787"
nodehub_http "$origin/" | grep '<title>NodeHub' >/dev/null
nodehub_http "$origin/api/session" | jq -e --arg v "$version" '.version==$v and .requiresKey and (.initialized | not)' >/dev/null
docker compose down --volumes
rm "$bundle/.env"

host=panel.example.org
nodehub_install --domain "$host" --port 18788
grep -Fq "https://$host/" "$install_output"
grep -qx 'COOKIE_SECURE=true' "$bundle/.env"
test "$(docker compose port nodehub 8787)" = '127.0.0.1:18788'
docker compose down --volumes
rm "$bundle/.env"
printf '%s\n' 'IPv4 on a custom port and fresh domain installer configuration passed.'

# Upgrade a previous release in place. Keep credentials and device URLs out of logs.
cp compose.ghcr.yaml "$bundle/compose.ghcr.yaml"
export COMPOSE_FILE="$bundle/compose.ghcr.yaml"
test "$(docker compose config --images)" = "$registry"
cp "$COMPOSE_FILE" "$work/new-compose.yaml"
nodehub_http --location https://github.com/mini3535/nodehub/releases/download/v0.1.1/compose.ghcr.yaml -o "$COMPOSE_FILE"
test "$(docker compose config --images)" = "$old_registry"
docker compose pull
docker compose up -d --wait --wait-timeout 60
origin=http://127.0.0.1:8787
jar="$work/cookies"
password=$(openssl rand -hex 24)
key=$(docker compose exec -T nodehub /nodehub -show-setup-key)
test "${#key}" -eq 43
nodehub_http "$origin/api/session" | jq -e '.version=="0.1.1" and .requiresKey' >/dev/null
printf '{"key":"%s","password":"%s"}' "$key" "$password" |
    nodehub_http -c "$jar" -H 'Content-Type: application/json' -H 'X-NodeHub: 1' \
        -H "Origin: $origin" --data-binary @- "$origin/api/setup" | jq -e .ok >/dev/null
rev=$(nodehub_http -b "$jar" "$origin/api/state" | jq -er .rev)
jq -nc --argjson rev "$rev" '{rev:$rev,text:"socks5://node.example.invalid:1080#Upgrade-test",name:"Test device",sub:{name:"Upgrade test",format:"full",policyId:"select"}}' |
    nodehub_http -b "$jar" -H 'Content-Type: application/json' -H 'X-NodeHub: 1' \
        -H "Origin: $origin" --data-binary @- "$origin/api/convert/issue" >"$work/issue.json"
jq -er '"/s/"+.token' "$work/issue.json" >"$work/subpath"
printf 'url = "%s%s"\n' "$origin" "$(cat "$work/subpath")" |
    nodehub_http --config - >"$work/pre-upgrade.yaml"
grep -q 'node.example.invalid' "$work/pre-upgrade.yaml"

cp "$work/new-compose.yaml" "$COMPOSE_FILE"
printf '%s\n' 'COOKIE_SECURE=true' 'NODEHUB_PORT=18788' >"$bundle/.env"
docker tag "$image" "$registry"
docker compose up -d --wait --wait-timeout 60 --pull never
nodehub_http http://127.0.0.1:18788/api/session |
    jq -e --arg v "$version" '.initialized and .version==$v' >/dev/null
test "$(docker compose port nodehub 8787)" = '127.0.0.1:18788'
docker compose exec -T nodehub /nodehub -healthcheck

# Adapt the published example to a CA local to the test and a loopback listener.
{
    printf '%s\n' '{' '    admin off' '    skip_install_trust' '    auto_https disable_redirects' '}'
    sed -e "s/$host {/$host:18443 {\n    tls internal\n    bind 127.0.0.1/" \
        -e 's/127.0.0.1:8787/127.0.0.1:18788/' "$bundle/deploy/Caddyfile.panel"
} >"$work/Caddyfile"
export XDG_DATA_HOME="$work/caddy-data" XDG_CONFIG_HOME="$work/caddy-config"
mkdir -p "$XDG_DATA_HOME" "$XDG_CONFIG_HOME"
caddy validate --config "$work/Caddyfile" --adapter caddyfile
caddy run --config "$work/Caddyfile" --adapter caddyfile >"$work/caddy.log" 2>&1 &
caddy_pid=$!
ca="$XDG_DATA_HOME/caddy/pki/authorities/local/root.crt"
origin="https://$host:18443"
nodehub_https() { nodehub_http --resolve "$host:18443:127.0.0.1" --cacert "$ca" "$@"; }
count=0
until [ -s "$ca" ] && nodehub_https "$origin/healthz" >/dev/null 2>&1; do
    count=$((count + 1))
    if [ "$count" -ge 30 ] || ! kill -0 "$caddy_pid" 2>/dev/null; then cat "$work/caddy.log" >&2; exit 1; fi
    sleep 1
done
nodehub_https "$origin/" | grep '<title>NodeHub' >/dev/null
printf '{"password":"%s"}' "$password" |
    nodehub_https -c "$jar" -D "$work/login.headers" -H 'Content-Type: application/json' \
        -H 'X-NodeHub: 1' -H "Origin: $origin" --data-binary @- "$origin/api/login" | jq -e .ok >/dev/null
grep -qi '^Set-Cookie: nodehub_session=.*; HttpOnly; Secure; SameSite=Strict' "$work/login.headers"
nodehub_https -b "$jar" "$origin/api/session" | jq -e .authenticated >/dev/null
nodehub_https -b "$jar" "$origin/api/state" | jq -e '.nodes | any(.name=="Upgrade-test")' >/dev/null
printf 'url = "%s%s"\n' "$origin" "$(cat "$work/subpath")" |
    nodehub_https --config - | cmp "$work/pre-upgrade.yaml" -
printf '%s\n' 'HTTPS login with Secure Cookie and preserved v0.1.1 nodes and subscription passed.'

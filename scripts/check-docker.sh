#!/bin/sh
# Smoke test for an isolated Linux AMD64 CI runner with an empty Docker store.
set -eu
cd "$1"
version=$2
test "${GITHUB_ACTIONS:-}" = true || { echo 'Run only on a disposable GitHub-hosted runner.' >&2; exit 1; }
work=$(mktemp -d)
image="nodehub:$version"
registry="ghcr.io/mini3535/nodehub:$version"
old_registry=ghcr.io/mini3535/nodehub:0.1.8
unset COMPOSE_PROJECT_NAME COMPOSE_FILE
bundle="$work/nodehub-v$version-docker"
offline_dir="$work/offline-project"
mkdir -p "$offline_dir"
manifest="$offline_dir/compose.yaml"
caddy_pid=
acme_container=
nodehub_cleanup() {
    if [ -n "$acme_container" ]; then docker rm -f "$acme_container" >/dev/null || true; fi
    if [ -n "$caddy_pid" ]; then kill "$caddy_pid" 2>/dev/null || true; wait "$caddy_pid" 2>/dev/null || true; fi
    if [ -f "$work/probe.yaml" ]; then docker compose -p nh-probe-test -f "$work/probe.yaml" down || true; fi
    if [ -f "$manifest" ]; then docker compose -f "$manifest" down --volumes || true; fi
    # Certificate copies are owned by the service UID inside this test directory.
    sudo rm -rf -- "$work"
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
# Check both optional image payloads against the exact release binary.
cf_image="nodehub:$version-cloudflare"
for arch in arm64 amd64; do
    docker load -i "nodehub-v$version-linux-$arch-cloudflare.docker.tar.gz"
    cid=$(docker create --platform "linux/$arch" "$cf_image" -version)
    docker cp "$cid:/nodehub" "$work/cf-app-$arch"
    docker rm "$cid"
    cmp "$work/app-$arch" "$work/cf-app-$arch"
    if [ "$arch" = arm64 ]; then docker image rm "$cf_image"; fi
done
test "$(docker run --rm --network none --read-only --env HOME=/tmp --tmpfs /tmp --entrypoint /usr/local/bin/node "$cf_image" /opt/cloudflare/node_modules/cf/bin/cf --version)" = 1.4.0
cf_dir="$work/test-browser-auth"
mkdir -m 700 "$cf_dir"
printf 'BROWSER_AUTH=1\n' > "$cf_dir/dns.env"
chmod 600 "$cf_dir/dns.env"
docker run --rm --network none --read-only --user 0:0 --cap-drop ALL --cap-add CHOWN --cap-add FOWNER --cap-add DAC_OVERRIDE \
    --env TLS_HOSTNAME=panel.example.org --mount "type=bind,src=$cf_dir,dst=/tls" "$cf_image" -prepare-dns cloudflare-device
test "$(sudo stat -c '%a:%u:%g' "$cf_dir/oauth")" = 700:10001:10001
docker run --rm --network none --read-only --cap-drop ALL --env TLS_HOSTNAME=panel.example.org \
    --mount "type=bind,src=$cf_dir,dst=/tls,readonly" "$cf_image" -check-dns cloudflare-device
cf_fixture="$work/cf-fixture"
mkdir "$cf_fixture"
python3 - "$GITHUB_WORKSPACE/scripts/check-cloudflare.py" "$cf_fixture/fixture.mjs" <<'PYTHON'
import runpy,sys
from pathlib import Path
fixture=runpy.run_path(sys.argv[1])['FIXTURE']
Path(sys.argv[2]).write_text("process.env.NH_CF_TRACE='/tls/oauth/test-trace';\nprocess.env.WRANGLER_CF_AUTHORIZATION_TOKEN='fixture-cookie';\n"+fixture)
PYTHON
cat > "$cf_fixture/node-wrapper" <<'WRAPPER'
#!/bin/sh
exec /usr/local/bin/node-real --import /fixture.mjs "$@"
WRAPPER
cat > "$cf_fixture/Dockerfile" <<DOCKERFILE
FROM $cf_image
USER 0:0
RUN mv /usr/local/bin/node /usr/local/bin/node-real
COPY --chmod=0755 node-wrapper /usr/local/bin/node
COPY fixture.mjs /fixture.mjs
USER 10001:10001
DOCKERFILE
docker build --network none -t nodehub-cf-fixture:test "$cf_fixture"
docker run --rm --network none --read-only --cap-drop ALL --tmpfs /tmp:size=16m,mode=1777 \
    --mount "type=bind,src=$cf_dir,dst=/tls" nodehub-cf-fixture:test \
    -cloudflare-login -tls-name panel.example.org > "$work/browser-auth.log" 2>&1
grep -Fq 'https://dash.cloudflare.com/oauth2/device?user_code=TEST-CODE' "$work/browser-auth.log"
grep -q '授权已保存' "$work/browser-auth.log"
if grep -Eq 'fixture-access|fixture-refresh' "$work/browser-auth.log"; then exit 1; fi
printf '%s\n' 'Optional image payloads, unprivileged device login, saved state and prefilled official link passed without network access.'
# Use no network or real provider account. The unprivileged service must be
# able to read the staged file, fail closed and remain manageable after a
# failed first issuance. No test volume is shared with another instance.
dns_dir="$work/test-dns"
mkdir -m 700 "$dns_dir"
printf '%s\n' 'API_TOKEN=private-dns-test-fixture' > "$dns_dir/dns.env"
chmod 600 "$dns_dir/dns.env"
docker run --rm --network none --read-only --user 0:0 --cap-drop ALL --cap-add CHOWN --cap-add FOWNER --cap-add DAC_OVERRIDE \
    --mount "type=bind,src=$dns_dir,dst=/tls" "$image" -prepare-dns cloudflare
test "$(sudo stat -c '%a:%u:%g' "$dns_dir/dns.env")" = 400:10001:10001
docker run --rm --network none --read-only --cap-drop ALL --mount "type=bind,src=$dns_dir,dst=/tls,readonly" "$image" -check-dns cloudflare
acme_container=$(docker run -d --network none --read-only --cap-drop ALL --tmpfs /data:uid=10001,gid=10001,mode=700 \
    --mount "type=bind,src=$dns_dir,dst=/tls,readonly" -e TLS_HOSTNAME=panel.example.test -e ACME_METHOD=cloudflare \
    -e ACME_EMAIL=owner@example.org "$image")
for attempt in $(seq 1 25); do
    docker logs "$acme_container" > "$work/acme.log" 2>&1
    if grep -q 'DNS-01 失败' "$work/acme.log"; then break; fi
    sleep 1
done
grep -q 'DNS-01 失败' "$work/acme.log"
if grep -q 'private-dns-test-fixture' "$work/acme.log"; then exit 1; fi
if docker exec "$acme_container" /nodehub -healthcheck; then exit 1; fi
docker exec "$acme_container" /nodehub -cert-action pause
if docker exec "$acme_container" /nodehub -cert-action check; then exit 1; fi
docker exec "$acme_container" /nodehub -cert-action resume
docker rm -f "$acme_container" >/dev/null
acme_container=
printf '%s\n' 'DNS file permissions, isolated issuance failure, health and certificate controls passed.'
unzip -q "nodehub-v$version-docker.zip" -d "$work"
install_output="$work/install.log"
nodehub_http() { curl --noproxy '*' --fail --silent --show-error --max-time 10 "$@"; }
nodehub_install() {
    if ! sh "$bundle/install.sh" "$offline_dir" "$@" >"$install_output" 2>&1; then
        cat "$install_output" >&2
        exit 1
    fi
}
nodehub_reject_install() {
    if sh "$bundle/install.sh" "$offline_dir" "$@" >"$install_output" 2>&1; then
        echo 'Installer unexpectedly accepted these arguments or an existing deployment.' >&2
        exit 1
    fi
}
nodehub_reject_install --ip 256.0.0.1
nodehub_reject_install --ip 127.0.0.1
nodehub_reject_install --domain https://panel.example.org/path
nodehub_reject_install --domain '-panel.example.org'
nodehub_reject_install --port 65536
nodehub_reject_install --https-port 8443
nodehub_reject_install --domain panel.example.org --https-port 0
nodehub_reject_install --domain panel.example.org --https-port 8969 --port 8969
nodehub_reject_install --port 0
nodehub_reject_install --ip 192.0.2.10 --domain panel.example.org
test ! -e "$offline_dir/.env"
printf '%s\n' 'NODEHUB_PORT=18886' >"$offline_dir/.env"
nodehub_reject_install --ip 192.0.2.10 --confirm-ip
grep -q '已有 .env' "$install_output"
grep -qx 'NODEHUB_PORT=18886' "$offline_dir/.env"
rm "$offline_dir/.env"

host_ip=$(ip -4 route get 192.0.2.1 | awk '{for (i=1; i<NF; i++) if ($i=="src") {print $(i+1); exit}}')
test -n "$host_ip"
nodehub_install --local
cat "$install_output"
grep -q 'http://127.0.0.1:8787/' "$install_output"
offline_compose() { docker compose -f "$manifest" "$@"; }
published=$(offline_compose port nodehub 8787)
printf 'Default publish result: %s\n' "$published"
test "$published" = '127.0.0.1:8787'
nodehub_http http://127.0.0.1:8787/healthz >/dev/null
if nodehub_http "http://$host_ip:8787/healthz" 2>/dev/null; then
    echo 'Loopback binding is exposed on the primary interface.' >&2
    exit 1
fi
nodehub_reject_install --local --port 18001
grep -q '发现已有' "$install_output"
grep -qx 'NODEHUB_PORT=8787' "$offline_dir/.env"
offline_compose down
nodehub_reject_install --local --port 18001
grep -q '发现已有' "$install_output"
grep -qx 'NODEHUB_PORT=8787' "$offline_dir/.env"
printf '%s\n' 'Loopback bind, validation and protection of an existing container or volume passed.'

# Reconfiguration operates on the installed, running application. Restore the
# container removed above after verifying protection of its persistent volume.
offline_compose up -d --wait --wait-timeout 60 --pull never
before_id=$(docker inspect -f '{{.Image}}' "$(docker compose -f "$manifest" ps -q nodehub)")
nodehub_install --reconfigure --direct "$host_ip" --port 18787 --confirm-ip
test "$(docker inspect -f '{{.Image}}' "$(docker compose -f "$manifest" ps -q nodehub)")" = "$before_id"
! grep -q '载入\|拉取\|下载并核对' "$install_output"
# A no-op reconfiguration must leave the same container running.
before_container=$(docker compose -f "$manifest" ps -q nodehub)
nodehub_install --reconfigure
test "$(docker compose -f "$manifest" ps -q nodehub)" = "$before_container"
# A missing HTTPS proxy must fail its entry check, then allow direct repair.
set +e
sh "$bundle/install.sh" "$offline_dir" --reconfigure --domain https://panel.example.invalid:4856/ >"$install_output" 2>&1
failed_rc=$?
set -e
test "$failed_rc" = 2
grep -q 'HTTPS 网站尚未就绪' "$install_output"
grep -q 'c → 1' "$install_output"
nodehub_install --proxy
grep -Fq 'listen 4856 ssl;' "$install_output"
grep -Fq 'reverse_proxy 127.0.0.1:18787' "$install_output"
nodehub_install --restore-entry --confirm-ip
test "$(docker inspect -f '{{.Image}}' "$(docker compose -f "$manifest" ps -q nodehub)")" = "$before_id"
grep -Fq "http://$host_ip:18787/" "$install_output"
origin="http://$host_ip:18787"
nodehub_http "$origin/" | grep '<title>NodeHub' >/dev/null
nodehub_http "$origin/api/session" | jq -e --arg v "$version" '.version==$v and .requiresKey and (.initialized | not)' >/dev/null
nodehub_install --upgrade
grep -Fq "http://$host_ip:18787/" "$install_output"
nodehub_install --status
grep -Fq "http://$host_ip:18787/" "$install_output"
# Run the probe configuration generated by the browser against this new instance.
# Both the cookie jar and the one-time probe configuration stay inside $work.
probe_post() {
    nodehub_http -b "$work/probe-jar" -c "$work/probe-jar" -H 'Content-Type: application/json' \
        -H 'X-NodeHub: 1' -H "Origin: $origin" --data-binary @- "$origin/api/$1"
}
probe_get() { nodehub_http -b "$work/probe-jar" "$origin/api/$1"; }
probe_compose() { docker compose -p nh-probe-test -f "$work/probe.yaml" "$@"; }
docker tag "$image" "$registry"
key=$(offline_compose exec -T nodehub /nodehub -show-setup-key)
probe_password=$(openssl rand -hex 24)
printf '{"key":"%s","password":"%s"}' "$key" "$probe_password" | probe_post setup | jq -e .ok >/dev/null
rev=$(probe_get state | jq -er .rev)
server_id=$(printf '{"rev":%s,"server":{"name":"Probe test","host":"test.example.invalid"}}' "$rev" | probe_post servers/save | jq -er .id)
probe_key=$(printf '{"rev":%s,"id":"%s"}' "$((rev+1))" "$server_id" | probe_post probes/issue | jq -er .probeToken)
test "${#probe_key}" -eq 43
sed "s@REPLACE_ADDRESS@$origin@g; s/REPLACE_KEY/$probe_key/g" "$RUNNER_TEMP/probe-template.yaml" >"$work/probe.yaml"
probe_compose up --pull never -d
for _ in $(seq 1 30); do
    if probe_get probes | jq -e '.points | length == 1' >/dev/null; then break; fi
    sleep 1
done
probe_get probes | jq -e --arg id "$server_id" '.points[0] | .serverId == $id and .memoryTotal > 0 and .diskTotal > 0 and .cpu >= 0 and .cpu <= 100' >/dev/null
probe_compose down
rm -f "$work/probe.yaml"
printf '{"rev":%s,"id":"%s"}' "$((rev+2))" "$server_id" | probe_post probes/revoke | jq -e .ok >/dev/null
probe_get probes | jq -e '.points | length == 0' >/dev/null
printf '%s\n' 'Browser-generated Compose, Linux metrics and probe revocation passed.'
test ! -e "$bundle/.env"
(cd "$bundle" && sha256sum -c SHA256SUMS)
# Native HTTPS uses the same application image and a private, read-only mount.
# Certificates and credentials below exist only in this disposable runner.
mkdir "$work/native-tls"
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 1 \
    -subj /CN=NodeHub-Deployment-Test-CA -addext 'basicConstraints=critical,CA:TRUE' \
    -keyout "$work/native-tls/ca.key" -out "$work/native-tls/ca.crt" 2>/dev/null
openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes \
    -subj /CN=panel.example.org -addext 'subjectAltName=DNS:panel.example.org' \
    -addext 'extendedKeyUsage=serverAuth' -keyout "$work/native-tls/server.key" -out "$work/native-tls/server.csr" 2>/dev/null
openssl x509 -req -in "$work/native-tls/server.csr" -CA "$work/native-tls/ca.crt" -CAkey "$work/native-tls/ca.key" \
    -CAcreateserial -days 1 -copy_extensions copy -out "$work/native-tls/server.crt" 2>/dev/null
printf '%s\n' '127.0.0.1 panel.example.org' | sudo tee -a /etc/hosts >/dev/null
export CURL_CA_BUNDLE="$work/native-tls/ca.crt"
image_before=$(docker inspect -f '{{.Image}}' "$(offline_compose ps -q nodehub)")
nodehub_install --reconfigure --tls https://panel.example.org:18444/ --tls-cert "$work/native-tls/server.crt" --tls-key "$work/native-tls/server.key"
test "$(docker inspect -f '{{.Image}}' "$(offline_compose ps -q nodehub)")" = "$image_before"
! grep -q '载入\|拉取\|下载并核对' "$install_output"
test "$(offline_compose port nodehub 8787)" = 0.0.0.0:18444
origin=https://panel.example.org:18444
nodehub_http "$origin/" | grep '<title>NodeHub' >/dev/null
printf '{"password":"%s"}' "$probe_password" | nodehub_http -c "$work/probe-jar" -D "$work/native-tls/headers" \
    -H 'Content-Type: application/json' -H 'X-NodeHub: 1' -H "Origin: $origin" --data-binary @- "$origin/api/login" | jq -e .ok >/dev/null
grep -qi '^Set-Cookie: nodehub_session=.*; HttpOnly; Secure; SameSite=Strict' "$work/native-tls/headers"
probe_get state | jq -e '.servers | length == 1' >/dev/null
container_before=$(offline_compose ps -q nodehub)
nodehub_install --reconfigure
test "$(offline_compose ps -q nodehub)" = "$container_before"
nodehub_install --status
cp "$offline_dir/.env" "$work/native-tls/saved.env"
printf '%s\n' invalid > "$work/native-tls/invalid.crt"
nodehub_reject_install --reconfigure --tls https://panel.example.org:18444/ --tls-cert "$work/native-tls/invalid.crt" --tls-key "$work/native-tls/server.key"
cmp "$offline_dir/.env" "$work/native-tls/saved.env"
test "$(offline_compose ps -q nodehub)" = "$container_before"
nodehub_install --upgrade
nodehub_http "$origin/api/session" | jq -e '.initialized' >/dev/null
# Reload renewed certificates through a new private directory and keep the data.
openssl x509 -req -in "$work/native-tls/server.csr" -CA "$work/native-tls/ca.crt" -CAkey "$work/native-tls/ca.key" \
    -CAcreateserial -days 2 -copy_extensions copy -out "$work/native-tls/renewed.crt" 2>/dev/null
# Verify a mounted replacement without rebuilding or restarting the application.
container_before=$(offline_compose ps -q nodehub)
tls_path=$(sed -n 's/^NODEHUB_TLS_DIR=//p' "$offline_dir/.env")
nodehub_install --cert status
grep -q '热加载已开启' "$install_output"
sudo install -m 400 -o 10001 -g 10001 "$work/native-tls/renewed.crt" "$offline_dir/$tls_path/update.pem"
sudo mv "$offline_dir/$tls_path/update.pem" "$offline_dir/$tls_path/cert.pem"
nodehub_install --cert check
for attempt in $(seq 1 15); do
    if openssl s_client -connect 127.0.0.1:18444 -servername panel.example.org </dev/null 2>/dev/null | openssl x509 -outform PEM > "$work/native-tls/served.pem" && cmp -s "$work/native-tls/served.pem" "$work/native-tls/renewed.crt"; then break; fi
    sleep 1
done
cmp "$work/native-tls/served.pem" "$work/native-tls/renewed.crt"
test "$(offline_compose ps -q nodehub)" = "$container_before"
nodehub_install --reconfigure --tls-cert "$work/native-tls/renewed.crt" --tls-key "$work/native-tls/server.key"
nodehub_install --reconfigure --port 18445
origin=https://panel.example.org:18445
nodehub_http "$origin/api/session" | jq -e '.initialized' >/dev/null
nodehub_install --reconfigure --direct "$host_ip" --port 18787 --confirm-ip
origin="http://$host_ip:18787"
nodehub_http "$origin/api/session" | jq -e '.initialized' >/dev/null
! grep -q '^TLS_CERT_FILE=' "$offline_dir/.env"
unset CURL_CA_BUNDLE
printf '%s\n' 'Native HTTPS, local health, Secure Cookie, invalid certificate protection, renewal, port change and HTTP repair passed.'
offline_compose down --volumes
printf '%s\n' 'Offline IP reconfiguration, status, repeat upgrade and unchanged package passed.'

host=panel.example.org
# Upgrade a previous release in place. Keep credentials and device URLs out of logs.
cp compose.ghcr.yaml "$bundle/compose.ghcr.yaml"
export COMPOSE_FILE="$bundle/compose.ghcr.yaml"
manifest=$COMPOSE_FILE
export COMPOSE_PROJECT_NAME="nodehub-test-$$"
test "$(docker compose config --images)" = "$registry"
cp "$COMPOSE_FILE" "$work/new-compose.yaml"
nodehub_http --location https://github.com/mini3535/nodehub/releases/download/v0.1.8/compose.ghcr.yaml -o "$COMPOSE_FILE"
test "$(docker compose config --images)" = "$old_registry"
docker compose pull
docker compose up -d --wait --wait-timeout 60
origin=http://127.0.0.1:8787
jar="$work/cookies"
password=$(openssl rand -hex 24)
key=$(docker compose exec -T nodehub /nodehub -show-setup-key)
test "${#key}" -eq 43
nodehub_http "$origin/api/session" | jq -e '.version=="0.1.8" and .requiresKey' >/dev/null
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
printf '%s\n' 'HTTPS login with Secure Cookie and preserved v0.1.8 nodes and subscription passed.'

# Exercise a fictional encoded VLESS link over the upgraded HTTPS panel.
rev=$(nodehub_https -b "$jar" "$origin/api/state" | jq -er .rev)
authority=$(printf '%s' 'none:12345678-1234-4234-9234-000000000345@router.example.invalid:1443' | base64 -w 0)
link="vless://$authority?remarks=Router%20A&tls=1&peer=cdn.example.invalid&udp=1&xtls=2&pbk=MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY&sid=0123abcdef&fingerprint=chrome"
jq -nc --argjson rev "$rev" --arg text "$link" '{rev:$rev,text:$text,name:"Test router",sub:{name:"Router",format:"full",policyId:"select"}}' |
    nodehub_https -b "$jar" -H 'Content-Type: application/json' -H 'X-NodeHub: 1' \
        -H "Origin: $origin" --data-binary @- "$origin/api/convert/issue" >"$work/router.json"
jq -er '"/s/"+.token' "$work/router.json" >"$work/router-subpath"
printf 'url = "%s%s"\n' "$origin" "$(cat "$work/router-subpath")" |
    nodehub_https --config - >"$work/router.yaml"
for field in 'name: Router A' 'flow: xtls-rprx-vision' 'servername: cdn.example.invalid' 'client-fingerprint: chrome' 'reality-opts:' '0123abcdef' 'proxy-groups:'; do
    grep -Fq "$field" "$work/router.yaml"
done
printf '%s\n' 'Encoded VLESS to Mihomo device subscription on upgraded Docker passed.'

# Test the released installer with real Docker and the same TLS proxy.
# Substitute the two GitHub downloads until this release is published.
docker compose down --volumes
export REAL_DOCKER="$(command -v docker)" REAL_CURL="$(command -v curl)"
export RELEASE_DIR="$PWD" WIZARD_CA="$ca"
mkdir "$work/bin" "$work/new" "$work/repeat"
cat > "$work/bin/docker" <<'DOCKER'
#!/bin/sh
case "$*" in
    *' compose --env-file .env --project-name nodehub --file compose.yaml pull') exit 0 ;;
    *) exec "$REAL_DOCKER" "$@" ;;
esac
DOCKER
cat > "$work/bin/curl" <<'CURL'
#!/bin/sh
case "$*" in
    *github.com/mini3535/nodehub/releases/download/*/compose.ghcr.yaml)
        while [ "$1" != -o ]; do shift; done
        cp "$RELEASE_DIR/compose.ghcr.yaml" "$2" ;;
    *https://panel.example.org:18443/*)
        shift
        exec "$REAL_CURL" -q --resolve panel.example.org:18443:127.0.0.1 --cacert "$WIZARD_CA" "$@" ;;
    *https://panel.example.org/*)
        shift
        exec "$REAL_CURL" -q --connect-to panel.example.org:443:127.0.0.1:18443 --cacert "$WIZARD_CA" "$@" ;;
    *http://127.0.0.1:*) exec "$REAL_CURL" "$@" ;;
    *) exit 1 ;;
esac
CURL
chmod +x "$work/bin/"*
export PATH="$work/bin:$PATH"
unset COMPOSE_PROJECT_NAME COMPOSE_FILE
cd "$work/new"
wizard() { sh "$RELEASE_DIR/install-online.sh" "$@"; }
if ! wizard --domain "$host" --port 18788 >"$work/log" 2>&1; then
    cat "$work/log" >&2
    exit 1
fi
export COMPOSE_FILE="$work/new/compose.yaml"
manifest=$COMPOSE_FILE
cat "$work/log"
grep -Fq '已通过 HTTPS 验证，在浏览器打开 https://panel.example.org/' "$work/log"
test "$(docker compose port nodehub 8787)" = 127.0.0.1:18788
key=$(docker compose exec -T nodehub /nodehub -show-setup-key)
if grep -Fq "$key" "$work/log"; then exit 1; fi
printf '{"password":"%s","key":"%s"}' "$password" "$key" |
    "$REAL_CURL" -fsS --noproxy '*' --connect-to panel.example.org:443:127.0.0.1:18443 --cacert "$ca" \
        -H "Origin: https://$host" -H 'X-NodeHub: 1' -H 'Content-Type: application/json' \
        -D "$work/headers" --data-binary @- "https://$host/api/setup" | jq -e .ok
grep -qi '^Set-Cookie: nodehub_session=.*; HttpOnly; Secure; SameSite=Strict' "$work/headers"
reject_repeat() {
    if (unset COMPOSE_FILE; cd "$work/repeat" && wizard --local) >"$work/reject" 2>&1; then exit 1; fi
    grep -Fq '发现已有' "$work/reject"
    test ! -e "$work/repeat/compose.yaml"
}
reject_repeat
# Upgrade from another directory, then repeat without overriding the entry point.
(unset COMPOSE_FILE; cd "$work/repeat"; wizard --upgrade --domain "$host" --https-port 18443 --port 18788)
(unset COMPOSE_FILE; wizard --status) >"$work/status"
grep -Fq '已通过 HTTPS 验证，在浏览器打开 https://panel.example.org:18443/' "$work/status"
if (unset COMPOSE_FILE; wizard --upgrade --local --port 18443) >"$work/reject" 2>&1; then exit 1; fi
grep -Fq '18443 已被占用' "$work/reject"
(unset COMPOSE_FILE; wizard --upgrade)
test "$(docker compose port nodehub 8787)" = 127.0.0.1:18788
grep -qx COOKIE_SECURE=true .env
test ! -e "$work/repeat/compose.yaml"
(unset COMPOSE_FILE; wizard --upgrade --ip "$host_ip" --port 18969 --confirm-ip) >"$work/ip"
grep -Fq "http://$host_ip:18969/" "$work/ip"
"$REAL_CURL" --noproxy '*' -fsS "http://$host_ip:18969/api/session" | jq -e .initialized >/dev/null
printf '%s\n' 'Custom HTTPS, occupied port, reconfiguration and IP access with existing data passed.'
docker compose down
reject_repeat
# Reuse the online installation with the offline installer and the real Caddy proxy.
(unset COMPOSE_FILE; sh "$bundle/install.sh" "$work/new" --upgrade --domain "$host" --port 18788 --https-port 18443) >"$work/offline-log"
grep -Fq '已通过 HTTPS 验证，在浏览器打开 https://panel.example.org:18443/' "$work/offline-log"
grep -qx 'COOKIE_SECURE=true' "$work/new/.env"
test "$(docker compose config --images)" = "$image"
"$REAL_CURL" --noproxy '*' --resolve "$host:18443:127.0.0.1" --cacert "$ca" -fsS "https://$host:18443/api/session" | jq -e .initialized >/dev/null
printf '%s\n' 'Shared installation menu, HTTPS, preserved data and offline upgrades passed.'

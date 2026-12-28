#!/bin/sh
# Smoke test for an isolated Linux AMD64 CI runner with an empty Docker store.
set -eu
cd "$1"
version=$2
test "${GITHUB_ACTIONS:-}" = true || { echo 'Run only on a disposable GitHub-hosted runner.' >&2; exit 1; }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export COMPOSE_PROJECT_NAME="nodehub-test-$$"
export COMPOSE_FILE=compose.yaml
image="nodehub:$version"
registry="ghcr.io/mini3535/nodehub:$version"
for arch in arm64 amd64; do
    docker load -i "nodehub-v$version-linux-$arch.docker.tar.gz"
    test "$(docker image inspect "$image" --format '{{.Os}}/{{.Architecture}} {{.Config.User}}')" = "linux/$arch 10001:10001"
    cid=$(docker create --platform "linux/$arch" "$image" -version)
    docker cp "$cid:/nodehub" "$work/app-$arch"
    docker rm "$cid"
    tar -xOzf "nodehub-v$version-linux-$arch.tar.gz" "nodehub-v$version-linux-$arch/nodehub" | cmp - "$work/app-$arch"
    if [ "$arch" = arm64 ]; then docker image rm "$image"; fi
done
docker compose config --quiet
test "$(docker compose -f compose.ghcr.yaml config --images)" = "$registry"
trap 'rm -rf "$work"; docker compose down --volumes' EXIT
unzip -q "nodehub-v$version-docker.zip" -d "$work"
sh "$work/nodehub-v$version-docker/install.sh"
if sh "$work/nodehub-v$version-docker/install.sh" >/dev/null 2>&1; then
    echo 'The offline installer must stop before replacing an existing instance.' >&2
    exit 1
fi
docker compose exec -T nodehub /nodehub -healthcheck
key=$(docker compose exec -T nodehub /nodehub -show-setup-key)
test "${#key}" -eq 43
# Pass the ephemeral setup material on stdin. Never write it to the CI log.
printf '{"key":"%s","password":"%s"}' "$key" "$(openssl rand -hex 24)" |
    curl --noproxy '*' --fail --silent --show-error -H 'Content-Type: application/json' -H 'X-NodeHub: 1' \
    --data-binary @- http://127.0.0.1:8787/api/setup | grep -q '"ok":true'
docker compose down
docker tag "$image" "$registry"
export COMPOSE_FILE=compose.ghcr.yaml
docker compose up -d --wait --wait-timeout 60 --pull never
docker compose exec -T nodehub /nodehub -healthcheck
curl --noproxy '*' --fail --silent --show-error http://127.0.0.1:8787/api/session | grep -q '"initialized":true'
echo 'Both architectures match the release programs. Both Compose paths and volume persistence passed.'

#!/bin/sh
# Build with locked dependencies and a separate release stage.
set -eu
cd "$(dirname "$0")/.."
export COPYFILE_DISABLE=1
out="${1:-.release}"
mkdir -p "$out" bin
out=$(cd "$out" && pwd)
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
(cd web && npm ci --no-audit --no-fund && npm run build)
# Download modules for all release targets before collecting their licenses.
go mod download
go mod verify
go vet ./...
go test -count=1 ./...
./scripts/notices.sh
build_binary() {
    CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags='-s -w' -o "$1" .
}
build_binary bin/nodehub
version=$(./bin/nodehub -version | awk '{print $2}')
if [ "${BROWSER_TEST:-0}" = 1 ]; then
    (cd web && npm run test:browser)
fi
for target in linux-amd64 linux-arm64 darwin-arm64; do
    name="nodehub-v$version-$target"
    dir="$stage/$name"
    mkdir -p "$dir"
    GOOS=${target%-*} GOARCH=${target#*-} build_binary "$dir/nodehub"
    cp LICENSE THIRD_PARTY_NOTICES.txt README.md SECURITY.md CONTRIBUTING.md CHANGELOG.md "$dir/"
    cp -R docs examples "$dir/"
    cp -R deploy "$dir/"
    mkdir -p "$dir/cloudflare"
    cp cloudflare/package.json cloudflare/package-lock.json cloudflare/Dockerfile cloudflare/README.md "$dir/cloudflare/"
    if [ "${target%-*}" = darwin ]; then
        cp scripts/start-demo.command "$dir/"
    fi
    if [ "${target%-*}" = linux ]; then
        cp deploy/Dockerfile.release "$dir/Dockerfile"
        cp .env.example compose.yaml "$dir/"
        printf '%s\n' '**' '!LICENSE' '!THIRD_PARTY_NOTICES.txt' '!nodehub' '!deploy/' '!deploy/data/' '!deploy/data/.keep' '!cloudflare/' '!cloudflare/**' >"$dir/.dockerignore"
        if [ "${DOCKER_IMAGES:-0}" = 1 ]; then
            # Export each platform separately without replacing a local image.
            docker buildx build --network=none --platform "linux/${target#*-}" \
                --label "org.opencontainers.image.version=$version" \
                --output "type=docker,dest=$stage/image.tar" -t "nodehub:$version" "$dir"
            gzip -n -c "$stage/image.tar" >"$out/$name.docker.tar.gz"
            docker buildx build --platform "linux/${target#*-}" \
                --label "org.opencontainers.image.version=$version" --file "$dir/cloudflare/Dockerfile" \
                --output "type=docker,dest=$stage/cloudflare.tar" -t "nodehub:$version-cloudflare" "$dir"
            gzip -n -c "$stage/cloudflare.tar" >"$out/$name-cloudflare.docker.tar.gz"
        fi
    fi
    tar -C "$stage" -czf "$out/$name.tar.gz" "$name"
done
cp scripts/install-online.sh compose.yaml deploy/compose.ghcr.yaml deploy/Caddyfile.panel "$out/"
python3 scripts/archive.py "$out" "$version"

#!/bin/sh
# Generate copyright notices for the dependencies linked in the release.
set -eu
cd "$(dirname "$0")/.."
test -f web/dist/dependencies.txt || { echo 'Build web first.' >&2; exit 1; }
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
{
    printf '%s\n\n' 'NodeHub • Bundled runtime dependencies' 'Go standard library'
    cat "$(go env GOROOT)/LICENSE"
    go list -m -f '{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}' all | while IFS='|' read -r name version dir; do
        if ! grep -Fq "$name $version" go.mod; then continue; fi
        test -f "$dir/LICENSE" || test -f "$dir/LICENSE.txt" || { echo "Missing license for $name" >&2; exit 1; }
        for info in "$dir"/LICENSE* "$dir"/SQLITE-LICENSE "$dir"/NOTICE; do
            if test -f "$info"; then
                printf '\n\n--- %s %s (%s) ---\n\n' "$name" "$version" "$(basename "$info")"
                python3 -c 'import re,sys; sys.stdout.buffer.write(re.sub(rb"[ \t]+(?=\r?$)", b"", sys.stdin.buffer.read(), flags=re.M))' < "$info"
            fi
        done
    done
    printf '\n\n--- Browser assets ---\n\n'
    cat web/dist/dependencies.txt
    printf '\n--- Vue ---\n\n'
    cat web/node_modules/vue/LICENSE
} > "$tmp"
cp "$tmp" THIRD_PARTY_NOTICES.txt

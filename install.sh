#!/bin/sh
# Stable entry point. Download and verify a released manager before running it.
set -eu
for tool in curl sha256sum awk grep mktemp; do
    command -v "$tool" >/dev/null 2>&1 || { printf '请先在服务器安装 %s。\n' "$tool" >&2; exit 1; }
done
[ "$(uname -s)" = Linux ] || { printf '%s\n' '请在部署 NodeHub 的 Linux 服务器运行安装器。' >&2; exit 1; }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
nodehub_download() {
    curl -q --fail --silent --show-error --location --proto '=https' --proto-redir '=https' \
        --connect-timeout 10 --max-time 60 --retry 3 "$@"
}
url=$(nodehub_download --output /dev/null --write-out '%{url_effective}' https://github.com/mini3535/nodehub/releases/latest)
tag=$(printf '%s' "$url" | awk -F/ '{print $NF}')
printf '%s\n' "$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || { printf '%s\n' '无法识别正式发行版，原服务未变更。' >&2; exit 1; }
base="https://github.com/mini3535/nodehub/releases/download/$tag"
for file in install-online.sh SHA256SUMS; do nodehub_download "$base/$file" --output "$work/$file"; done
(cd "$work" && awk '$2=="install-online.sh" {print; n++} END {if(n!=1) exit 1}' SHA256SUMS > installer.sha && sha256sum -c installer.sha) || {
    printf '%s\n' '发行文件校验失败，原服务未变更。' >&2; exit 1;
}
[ "$(sed -n 's/^version=//p' "$work/install-online.sh")" = "$(printf '%s' "$tag" | cut -c2-)" ] || { printf '%s\n' '发行版本不匹配，原服务未变更。' >&2; exit 1; }
sh -n "$work/install-online.sh"
case "$#" in
    0) set -- "$HOME/nodehub" ;;
    *) case "$1" in /*) ;; *) set -- "$HOME/nodehub" "$@" ;; esac ;;
esac
printf '已校验 NodeHub %s。已有部署会保留数据并显示管理菜单。\n' "$tag"
sh "$work/install-online.sh" "$@"

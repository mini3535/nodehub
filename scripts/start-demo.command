#!/bin/sh
# macOS local-only preview. An existing demo can be reopened without resetting it.
set -eu
cd "$(dirname "$0")"
if [ -f ./nodehub ]; then
    bin=./nodehub
elif [ -f ./nodehub/bin/nodehub ]; then
    bin=./nodehub/bin/nodehub
else
    bin=../bin/nodehub
fi
if [ ! -x "$bin" ]; then
    echo '未找到可执行的 NodeHub。请解压完整 macOS 发行包，或在源码目录完成构建。' >&2
    exit 1
fi
unset ADDR PORT DATA_DIR KEY_FILE PUBLIC_BASE_URL COOKIE_SECURE REQUIRE_SETUP_KEY
address=127.0.0.1:8787
url="http://$address/#convert"
demo_is_ready() {
    "$bin" -addr "$address" -healthcheck >/dev/null 2>&1 &&
        /usr/bin/curl --noproxy '*' --max-time 2 -fsS "http://$address/api/session" | /usr/bin/grep -q '"demo":true'
}
show_demo() {
    echo "NodeHub 本机演示  $url"
    echo '只使用虚构数据，不要粘贴真实凭据。'
    if [ "$(uname -s)" = Darwin ] && [ -z "${NODEHUB_NO_OPEN:-}" ]; then
        /usr/bin/open "$url" || echo '请手动打开上面的本机链接。'
    fi
}
if demo_is_ready; then
    show_demo
    exit 0
fi
"$bin" -addr "$address" -demo &
pid=$!
stop_demo() { kill -TERM "$pid" 2>/dev/null || true; }
trap stop_demo INT TERM HUP
for attempt in 1 2 3 4 5 6 7 8 9 10; do
    sleep 0.25
    if ! kill -0 "$pid" 2>/dev/null; then
        echo '启动失败。请检查本机 8787 端口是否已被其他服务使用。' >&2
        exit 1
    fi
    if demo_is_ready; then
        show_demo
        echo '保持这个窗口打开。按 Control+C 停止演示并清空临时数据。'
        wait "$pid"
        exit 0
    fi
done
stop_demo
echo '未能确认演示服务启动，请查看上面的提示。' >&2
exit 1

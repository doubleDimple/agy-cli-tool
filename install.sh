#!/bin/sh
set -eu

if [ -n "${AGY_HUD_BINARY:-}" ]; then
    exec "$AGY_HUD_BINARY" setup
fi

cd "$(dirname "$0")"
if ! command -v go >/dev/null 2>&1; then
    echo "从源码安装需要 Go 1.17+。也可以用 AGY_HUD_BINARY 指定已下载的可执行文件。" >&2
    exit 1
fi
build_dir=$(mktemp -d "${TMPDIR:-/tmp}/agy-hud.XXXXXXXX")
trap 'rm -rf "$build_dir"' EXIT
CGO_ENABLED=0 go build -trimpath -o "$build_dir/agy-hud" .
"$build_dir/agy-hud" setup

#!/bin/sh
# 编译 Windows 和 Mac 程序到 dist/。Mac 终端和 Windows 的 Git Bash 都能运行。
set -e
cd "$(dirname "$0")/.."
export CGO_ENABLED=0
build() { GOOS=$1 GOARCH=$2 go build -trimpath -ldflags='-s -w' -o "dist/$3" .; echo "dist/$3"; }
build windows amd64 agentdesk.exe
build darwin arm64 agentdesk-mac-arm64
build darwin amd64 agentdesk-mac-amd64
chmod +x dist/*

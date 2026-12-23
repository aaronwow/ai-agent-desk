#!/bin/sh
# Mac 上双击启动，每次都用最新代码。参数原样传给程序，例如 ./start.command -port 8791
cd "$(dirname "$0")" || exit 1
PATH="$PATH:/opt/homebrew/bin:/usr/local/go/bin:/usr/local/bin"
if ! command -v go >/dev/null 2>&1; then
  echo "没有找到 Go，请先安装：https://go.dev/dl/ ，装好后再双击一次。"
  exit 1
fi
echo "正在启动，第一次要下载依赖并编译，请稍等……"
exec go run . "$@"

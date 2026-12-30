#!/usr/bin/env bash
# 交叉编译 Windows 绿色便携版可执行文件（纯 Go，零 cgo）。
# 产物落在 dist-runtime/，与 web/ bin/ WebView2Loader.dll 组成便携目录。
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="${VERSION:-0.2.1}"
mkdir -p dist-runtime

# -H windowsgui：PE 子系统为 GUI，不弹黑色控制台窗口（日志已落盘 logs/）。
# -X main.Version：注入版本号到 PE 资源/运行时。
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -trimpath -ldflags "-s -w -H windowsgui -X main.Version=${VERSION}" \
  -o dist-runtime/aria-ng-desktop.exe ./cmd/desktop

echo "built: dist-runtime/aria-ng-desktop.exe (${VERSION})"

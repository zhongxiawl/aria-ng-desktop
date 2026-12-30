#!/usr/bin/env bash
# 组装 Windows 绿色便携 zip：先跑 build.sh 产出 exe，再打包运行时所需目录。
# 排除运行时生成的 data/ logs/ 与 WebView2 缓存，保证包体干净可复现。
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="${VERSION:-0.2.1}"
rm -f aria-ng-desktop-portable.zip

(
  cd dist-runtime
  zip -r -q ../aria-ng-desktop-portable.zip \
    aria-ng-desktop.exe WebView2Loader.dll web bin \
    -x "*.WebView2*" -x "*/data/*" -x "*/logs/*"
)

echo "packed: aria-ng-desktop-portable.zip (${VERSION})"

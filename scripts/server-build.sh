#!/bin/bash
# 在服务器上编译并替换程序。由 GitHub Actions 在检出指定提交后调用。
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"

export PATH="/usr/local/go/bin:/usr/local/node/bin:${PATH}"
export GOPROXY="${GOPROXY:-https://goproxy.cn,direct}"
export GOSUMDB="${GOSUMDB:-sum.golang.google.cn}"
export GOCACHE=/var/cache/clipbridge/go-build
export GOMODCACHE=/var/cache/clipbridge/go-mod
mkdir -p "$GOCACHE" "$GOMODCACHE"

for cmd in go node npm; do
  command -v "$cmd" >/dev/null || { echo "服务器上没有 $cmd"; exit 1; }
done

npm ci --prefix web --registry=https://registry.npmmirror.com
npm run build --prefix web

tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$tmp" ./cmd/server
install -o www -g www -m 755 "$tmp" /www/wwwroot/clipbridge/clipbridge.new
mv /www/wwwroot/clipbridge/clipbridge.new /www/wwwroot/clipbridge/clipbridge

env_file=/www/wwwroot/clipbridge/.env
touch "$env_file"
grep -q '^CLIPBRIDGE_ADDR=' "$env_file" || echo 'CLIPBRIDGE_ADDR=127.0.0.1:8091' >> "$env_file"
grep -q '^CLIPBRIDGE_SECURE_COOKIE=' "$env_file" || echo 'CLIPBRIDGE_SECURE_COOKIE=true' >> "$env_file"
chown www:www "$env_file"
chmod 600 "$env_file"

script=/www/server/go_project/vhost/scripts/clipbridge.sh
if [ ! -f "$script" ]; then
  echo "程序已编译。宝塔里还没有名为 clipbridge 的 Go 项目，添加后才会启动。"
  exit 0
fi
if [ -f /var/tmp/gopids/clipbridge.pid ]; then
  kill "$(cat /var/tmp/gopids/clipbridge.pid)" 2>/dev/null || true
  sleep 1
fi
bash "$script"

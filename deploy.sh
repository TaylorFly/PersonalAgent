#!/usr/bin/env bash
set -euo pipefail

app_dir=${APP_DIR:-/opt/swift}
repo_dir=$app_dir/repo
ref=${1:-origin/main}

if [[ ! -f "$app_dir/.env" ]]; then
  echo "缺少 $app_dir/.env，请先按 deploy/README.md 初始化服务器。" >&2
  exit 1
fi

git -C "$repo_dir" fetch origin main
git -C "$repo_dir" checkout --force "$ref"

cd "$repo_dir"
go build -o bin/swift.new ./cmd
mv -f bin/swift.new bin/swift
npm --prefix frontend ci --include=dev --no-audit --no-fund
npm --prefix frontend run build
docker build -t swift-browser:v2 browser-service
docker build -t agent-sandbox:dev -f internal/agent/sandbox/Dockerfile.agent .

sudo -n systemctl restart swift.service

for _ in $(seq 1 30); do
  if curl -fs http://127.0.0.1:8080/api/healthz >/dev/null; then
    echo "部署完成：$(git rev-parse --short HEAD)"
    exit 0
  fi
  sleep 1
done

echo "服务健康检查超时，请查看 journalctl -u swift.service" >&2
exit 1

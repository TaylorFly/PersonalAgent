#!/usr/bin/env bash
set -euo pipefail
umask 022

app_dir=${APP_DIR:-/opt/swift}
repo_dir=$app_dir/repo
health_timeout=${DEPLOY_HEALTH_TIMEOUT:-60s}

if [[ ! -f "$app_dir/.env" ]]; then
  echo "缺少 $app_dir/.env，请先按 deploy/README.md 初始化服务器。" >&2
  exit 1
fi

exec 9>"$app_dir/deploy.lock"
if ! flock -n 9; then
  echo '已有发布正在执行。' >&2
  exit 1
fi

old_release=
if [[ -L "$app_dir/current" ]]; then
  old_release=$(readlink -e "$app_dir/current")
fi

if [[ ${1:-} == rollback ]]; then
  if [[ ! -L "$app_dir/previous" ]]; then
    echo '没有可回退的上一版本。' >&2
    exit 1
  fi
  release=$(readlink -e "$app_dir/previous")
else
  git -C "$repo_dir" fetch origin main
  commit=$(git -C "$repo_dir" rev-parse --verify --end-of-options "${1:-origin/main}^{commit}")
  mkdir -p "$app_dir/releases"
  release=$(mktemp -d "$app_dir/releases/$commit.XXXXXX")
  chmod 755 "$release"
  git -C "$repo_dir" archive "$commit" | tar -x -C "$release"
  (cd "$release" && sha256sum migrations/*.up.sql) >"$release/migrations.sha256"
fi

if ! cmp -s "$release/migrations.sha256" "$app_dir/migrations.applied"; then
  echo '数据库迁移记录与目标版本不一致，请先按 deploy/README.md 手动迁移并更新记录。' >&2
  exit 1
fi

if [[ ${1:-} != rollback ]]; then
  (cd "$release" && go build -mod=readonly -o bin/swift ./cmd)
  npm --prefix "$release/frontend" ci --include=dev --no-audit --no-fund
  npm --prefix "$release/frontend" run build

  # 运行中的旧后端仍会按固定标签创建容器，构建期间不能覆盖这些标签。
  docker build -t "swift-browser:release-$commit" "$release/browser-service"
  docker build -t "agent-sandbox:release-$commit" -f "$release/internal/agent/sandbox/Dockerfile.agent" "$release"
  docker image inspect --format '{{.Id}}' "swift-browser:release-$commit" >"$release/browser-image"
  docker image inspect --format '{{.Id}}' "agent-sandbox:release-$commit" >"$release/sandbox-image"
fi

activate_release() {
  local target=$1 browser_image sandbox_image
  if ! cmp -s "$target/migrations.sha256" "$app_dir/migrations.applied"; then
    echo '目标版本需要不同的数据库结构，不能直接切换。' >&2
    return 1
  fi
  browser_image=$(cat "$target/browser-image") || return
  sandbox_image=$(cat "$target/sandbox-image") || return
  docker image inspect "$browser_image" "$sandbox_image" >/dev/null || return
  sudo -n systemctl stop swift.service || return
  docker tag "$browser_image" swift-browser:v2 || return
  docker tag "$sandbox_image" agent-sandbox:dev || return
  ln -sfnT "$target" "$app_dir/current" || return
  sudo -n systemctl start swift.service || return
  timeout "$health_timeout" bash -c '
    until curl --fail --silent http://127.0.0.1:8080/api/healthz >/dev/null; do
      sleep 1
    done
  '
}

restore_on_failure() {
  local status=$?
  trap - EXIT HUP INT TERM
  if [[ $status -ne 0 ]]; then
    echo '发布失败，停止新版本并尝试恢复旧版本。' >&2
    sudo -n systemctl stop swift.service || true
    if [[ -n $old_release ]] && activate_release "$old_release"; then
      echo "已恢复 $old_release" >&2
    else
      sudo -n systemctl stop swift.service || true
      if [[ -z $old_release && -L "$app_dir/current" ]]; then
        unlink "$app_dir/current"
      fi
      echo '未能恢复服务，请检查 journalctl -u swift.service。' >&2
    fi
  fi
  exit "$status"
}

trap restore_on_failure EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM
activate_release "$release"
if [[ -n $old_release ]]; then
  ln -sfnT "$old_release" "$app_dir/previous"
fi
trap - EXIT HUP INT TERM
echo "发布成功：$release"

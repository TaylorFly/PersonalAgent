#!/bin/sh
# Optional host timer. Only remove expired containers created by Browser Manager.
set -eu
now=$(date +%s)
ids=$(docker ps -aq --filter label=swift.browser --filter label=swift.expires)
for id in $ids; do
  expires=$(docker inspect --format '{{ index .Config.Labels "swift.expires" }}' "$id") || continue
  case "$expires" in
    ''|*[!0-9]*) continue ;;
  esac
  if [ "$now" -gt "$expires" ]; then
    docker rm -f "$id"
  fi
done

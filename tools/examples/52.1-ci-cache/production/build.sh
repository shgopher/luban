#!/bin/sh
# 本地/远程 Docker 通用：用环境变量切换缓存来源与导出位置。
set -eu

CACHE_SRC=${CACHE_SRC:-}
CACHE_DST=${CACHE_DST:-}
NO_CACHE=${NO_CACHE:-0}
TAG=${TAG:-luban521-app:verify}

set -- --builder default --progress=plain
if [ -n "$CACHE_SRC" ]; then
  set -- "$@" "--cache-from=type=local,src=$CACHE_SRC"
fi
if [ -n "$CACHE_DST" ]; then
  set -- "$@" "--cache-to=type=local,dest=$CACHE_DST,mode=max"
fi
if [ "$NO_CACHE" = "1" ]; then
  set -- "$@" --no-cache
fi
set -- "$@" -t "$TAG" .

docker buildx build "$@"

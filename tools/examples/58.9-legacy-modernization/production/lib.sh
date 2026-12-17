#!/usr/bin/env bash
# 生产版公共函数：被 run.sh / failures.sh / rollback.sh 引用。
GO_IMAGE=golang:1.27.1-bookworm
NGINX_IMAGE=nginx:1.27-alpine
NET=luban589-net

# 用远程已有的 golang 镜像跑 replay（静态单文件，无外部依赖）
replay() {
  docker run --rm --network "$NET" \
    -v "$PWD/replay:/work/replay:ro" \
    -v "$PWD/golden.jsonl:/work/golden.jsonl:ro" \
    -v "$PWD/cases.tsv:/work/cases.tsv:ro" \
    "$GO_IMAGE" sh -c "cd /work/replay && GO111MODULE=off go run main.go $*"
}

# 切换门面配置并热重载（不停掉旧系统，也不重建容器）
set_edge() {
  cp "nginx/$1" nginx/nginx.conf
  docker exec luban589-edge nginx -s reload
  sleep 1
  echo "门面配置已切到 nginx/$1 并 reload"
}

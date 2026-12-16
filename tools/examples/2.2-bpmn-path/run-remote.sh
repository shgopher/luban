#!/bin/bash
# 本机执行：把示例复制到远程服务器，优先在远程 Docker 里跑，并把 raw 回显拉回本地。
set -u
REMOTE="${REMOTE:-root@189.24.91.75}"
DIR=/root/luban22-20261216
HERE="$(cd "$(dirname "$0")" && pwd)"
ssh -o BatchMode=yes "$REMOTE" "mkdir -p $DIR/raw $DIR/fixtures $DIR/principle $DIR/production" || exit 1
scp -q "$HERE"/principle/main.go "$REMOTE:$DIR/principle/" || exit 1
scp -q "$HERE"/production/main.go "$REMOTE:$DIR/production/" || exit 1
scp -q "$HERE"/fixtures/* "$REMOTE:$DIR/fixtures/" || exit 1
scp -q "$HERE"/run-in-remote-docker.sh "$HERE"/run-git-rollback.sh "$REMOTE:$DIR/" || exit 1
ssh -o BatchMode=yes "$REMOTE" "cd $DIR && bash run-in-remote-docker.sh > raw/remote-docker-run.log 2>&1; echo DOCKER_RC=\$? >> raw/remote-docker-run.log" || exit 1
# 编译后的二进制留在远程自建目录，供 Git 回滚实验复用（容器里编译的是 /tmp，宿主不可见）。
ssh -o BatchMode=yes "$REMOTE" "cd $DIR && CGO_ENABLED=0 GO111MODULE=off go build -o luban22-gate production/main.go && bash run-git-rollback.sh > raw/remote-git-rollback.txt 2>&1; echo GIT_RC=\$? >> raw/remote-git-rollback.txt" || exit 1
scp -q "$REMOTE:$DIR/raw/*" "$HERE/raw/" || exit 1
echo "REMOTE_RAW_READY $HERE/raw"

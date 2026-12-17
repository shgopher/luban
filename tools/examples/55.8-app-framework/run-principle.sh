#!/bin/sh
# 55.8 原理版：远程 Docker（golang:1.24.5-alpine）验证
set -u
docker run --rm \
  -v /root/luban558-20261217/principle:/src -w /src \
  golang:1.24.5-alpine sh -c '
    go version
    go build -o /tmp/app . || exit 1
    echo "=== 1. version short-circuit ==="
    /tmp/app -version; echo "rc=$?"
    echo "=== 2. validate aggregate errors ==="
    /tmp/app -addr 127.0.0.1:70000 -log-level verbose -timeout 1ms; echo "rc=$?"
    run_case() {
      mode="$1"; label="$2"
      /tmp/app -config config.json $mode > /tmp/out.txt 2>&1 &
      pid=$!
      sleep 0.4
      kill -TERM $pid
      wait $pid; rc=$?
      sleep 0.05
      echo "=== $label mode=[$mode] rc=$rc ==="
      cat /tmp/out.txt
    }
    for i in 1 2 3; do run_case "" "parallel"; done
    for i in 1 2 3; do run_case "-serial" "serial"; done
    for i in 1 2 3; do run_case "-timeout=100ms" "parallel-timeout100"; done
  '
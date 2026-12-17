#!/bin/sh
# 55.8 生产版：远程 Docker（golang:1.24.5-alpine）验证 go.uber.org/fx v1.23.0
set -u
docker run --rm \
  -v /root/luban558-20261217/prod:/src -w /src \
  golang:1.24.5-alpine sh -c '
    set -u
    go version
    GOTOOLCHAIN=local go build -o /tmp/fxapp . || exit 1
    echo "BUILD_OK"
    echo "=== go list module ==="
    go list -m go.uber.org/fx

    echo "=== 1. normal start, healthz, SIGTERM graceful stop ==="
    /tmp/fxapp -addr 127.0.0.1:18088 > /tmp/normal.out 2>&1 &
    pid=$!
    sleep 0.6
    echo -n "healthz="; wget -qO- http://127.0.0.1:18088/healthz || echo "wget_failed"
    kill -TERM $pid
    wait $pid; rc=$?
    echo "normal rc=$rc"
    cat /tmp/normal.out

    echo "=== 2. failure path: OnStart(store) fails, rollback already-started hooks ==="
    /tmp/fxapp -addr 127.0.0.1:18089 -fail-at=store > /tmp/failstart.out 2>&1
    rc=$?
    echo "fail-start rc=$rc"
    cat /tmp/failstart.out

    echo "=== 3. failure path: port already in use (OnStart(http) fails) ==="
    /tmp/fxapp -addr 127.0.0.1:18090 > /tmp/holder.out 2>&1 &
    holder=$!
    sleep 0.6
    /tmp/fxapp -addr 127.0.0.1:18090 > /tmp/conflict.out 2>&1
    rc=$?
    echo "port-conflict rc=$rc"
    cat /tmp/conflict.out
    kill -TERM $holder; wait $holder; echo "holder rc=$?"

    echo "=== 4. failure path: OnStop respects ctx, exceeds fx.StopTimeout(200ms) ==="
    /tmp/fxapp -addr 127.0.0.1:18091 -slow-stop=1s -stop-timeout=200ms > /tmp/stoptimeout.out 2>&1 &
    pid=$!
    sleep 0.6
    kill -TERM $pid
    wait $pid; rc=$?
    echo "stop-timeout-respect-ctx rc=$rc"
    cat /tmp/stoptimeout.out

    echo "=== 5. failure path: OnStop ignores ctx (StopTimeout cannot preempt) ==="
    /tmp/fxapp -addr 127.0.0.1:18092 -slow-stop=1s -ignore-ctx -stop-timeout=200ms > /tmp/ignorectx.out 2>&1 &
    pid=$!
    sleep 0.6
    kill -TERM $pid
    wait $pid; rc=$?
    echo "stop-timeout-ignore-ctx rc=$rc"
    cat /tmp/ignorectx.out
  '
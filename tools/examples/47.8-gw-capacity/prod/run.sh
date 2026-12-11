#!/usr/bin/env bash
# 47.8 网关容量与控制面：Envoy 1.31 + 自写 ADS 控制面
# 幕次：A 首版生效 / B 秒级传播 / C~C3 三类坏配置 / D 控制面宕机 / E 单核 QPS / F 连接上限 / G 插件衰减 / H 回滚
# 前置：Docker 可用；镜像 envoyproxy/envoy:v1.31-latest、alpine:3.20；Go 1.24+（用到 go build -C）
set -uo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
NET=luban478
IMG=envoyproxy/envoy:v1.31-latest
ALPINE=alpine:3.20
CP=http://127.0.0.1:19000
GW=http://127.0.0.1:10000
ADMIN=http://127.0.0.1:9901
BURL=http://envoy:10000/api/ok   # 压测客户端在容器里，不能用宿主视角的 127.0.0.1

say() { printf '\n===== %s =====\n' "$1"; }
code() { curl -s --noproxy '*' -m 5 -o /dev/null -w '%{http_code}' "$1"; }
state() { curl -s --noproxy '*' -m 5 "$CP/state"; }
pub() { curl -s --noproxy '*' -m 5 "$CP/push?v=$1" >/dev/null; }
gstat() {
  curl -s --noproxy '*' -m 5 "$ADMIN/stats?filter=$1" | awk -v k="$1" '{n=$1; sub(/:$/,"",n); if(n==k){print $2; f=1}} END{if(!f) print 0}'
}
versions() {
  curl -s --noproxy '*' "$ADMIN/config_dump" | python3 -c '
import json,sys
d=json.load(sys.stdin)
for c in d["configs"]:
    t=c.get("@type","")
    if t.endswith("ListenersConfigDump"):
        print("listener="+c.get("version_info","?"), end=" ")
    if t.endswith("ClustersConfigDump"):
        print("cluster="+c.get("version_info","?"), end=" ")
print()'
}

cleanup() {
  docker rm -f luban478-envoy luban478-cp luban478-backend >/dev/null 2>&1 || true
}
trap cleanup EXIT

cleanup
docker network create "$NET" >/dev/null 2>&1 || true

say "0. 版本 + 编译 + 起后端与控制面"
docker run --rm "$IMG" --version 2>&1 | grep -m1 -i envoy | cut -c1-100
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -C "$ROOT/backend" -o "$ROOT/backend/backend_linux" .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -C "$ROOT/controlplane" -o "$ROOT/controlplane/bin/cp_linux" .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -C "$ROOT/bench" -o "$ROOT/bench/bench_linux" .
docker run -d --name luban478-backend --network "$NET" --network-alias backend \
  -v "$ROOT/backend:/app:ro" "$ALPINE" /app/backend_linux >/dev/null
docker run -d --name luban478-cp --network "$NET" --network-alias controlplane -p 19000:19000 \
  -v "$ROOT/controlplane/bin:/bin2:ro" "$ALPINE" /bin2/cp_linux >/dev/null
sleep 1.5
echo "控制面就绪：$(state)"

start_envoy() { # start_envoy <fd上限>
  docker rm -f luban478-envoy >/dev/null 2>&1 || true
  docker run -d --name luban478-envoy --network "$NET" --network-alias envoy --cpus=1 \
    --ulimit nofile="$1":"$1" -p 10000:10000 -p 9901:9901 \
    -v "$ROOT/conf:/etc/envoy:ro" "$IMG" -c /etc/envoy/bootstrap.yaml --log-level info >/dev/null
  for _ in $(seq 1 40); do
    curl -sf --noproxy '*' -m 2 -o /dev/null "$ADMIN/server_info" && return 0
    sleep 0.25
  done
  echo "Envoy 没起来"; docker logs luban478-envoy 2>&1 | tail -5; return 1
}

# ---------- A. 首版配置生效 ----------
say "A. 推 v1：listener 和 cluster 都从 ADS 拿，bootstrap 里没有一条路由"
start_envoy 65536
pub v1; sleep 1.2
echo "GET /api/ok -> $(code $GW/api/ok)   GET /api/v2 -> $(code $GW/api/v2)"
echo "控制面：$(state)"
echo "Envoy 侧版本：$(versions)"

# ---------- B. 秒级传播 ----------
say "B. 传播延迟：v1 / v2 来回切，测 /api/v2 变过来用多久"
for round in 1 2 3 4 5; do
  if [ $((round % 2)) -eq 1 ]; then tgt=v1; want=404; else tgt=v2; want=200; fi
  pub "$tgt"
  t0=$(python3 -c 'import time;print(int(time.time()*1000))')
  for _ in $(seq 1 300); do
    [ "$(code $GW/api/v2)" = "$want" ] && break
    sleep 0.01
  done
  t1=$(python3 -c 'import time;print(int(time.time()*1000))')
  printf '  推 %s：/api/v2 变 %s，用时 %dms\n' "$tgt" "$want" "$((t1-t0))"
  sleep 0.5
done

# ---------- C. 坏配置：proto 约束 ----------
say "C. 坏配置一：cluster 名字为空（proto 必填字段缺失）"
pub v3bad; sleep 2
echo "控制面：$(state)"
echo "流量：GET /api/ok -> $(code $GW/api/ok)   GET /api/v2 -> $(code $GW/api/v2)"
echo "--- 控制面这一轮的动作（顺序很重要）---"
docker logs luban478-cp 2>&1 | grep -aE "\[PUSH\] 推送 v3bad|\[NACK\]|\[ACK\] listener 接受 v3bad|\[REVERT\]" | tail -4
echo "--- Envoy 的拒绝日志 ---"
docker logs luban478-envoy 2>&1 | grep -m1 "rejected" | cut -c1-230

# ---------- C2. 坏配置：引用完整性 ----------
say "C2. 坏配置二：路由指向从没下发过的集群 ghost"
pub v5ghost; sleep 2
echo "控制面：$(state)"
echo "流量：GET /api/ghost -> $(code $GW/api/ghost)   GET /api/ok -> $(code $GW/api/ok)"
echo "--- Envoy 的拒绝日志 ---"
docker logs luban478-envoy 2>&1 | grep -m1 "unknown cluster" | cut -c1-200

# ---------- C3. 合法但业务错的配置 ----------
say "C3. 坏配置三：把 /api/ok 改写到后端不存在的位置——三处校验全部通过"
pub v7wrong; sleep 2
echo "控制面：$(state)"
echo "流量：GET /api/ok -> $(code $GW/api/ok)"
echo "Envoy 侧版本：$(versions)"

# ---------- D. 控制面宕机 ----------
say "D. 控制面停掉：数据面用内存里的旧配置继续服务"
pub v4good; sleep 1.5
echo "v4good 生效：/api/v4 -> $(code $GW/api/v4)"
docker stop luban478-cp >/dev/null
sleep 1
for i in 1 2 3 4 5; do
  printf '  控制面已停，第 %d 次请求 /api/v4 -> %s\n' "$i" "$(code $GW/api/v4)"
  sleep 0.4
done
echo "  数据面版本（没变）：$(versions)"
docker start luban478-cp >/dev/null
# Envoy 重连 ADS 有退避，给它 6 秒；这 6 秒里数据面一直用旧配置，不受影响
sleep 6
echo "控制面重启后 state：$(state)"
pub v1
t0=$(python3 -c 'import time;print(int(time.time()*1000))')
for _ in $(seq 1 60); do
  [ "$(code $GW/api/v2)" = "404" ] && break
  sleep 0.5
done
t1=$(python3 -c 'import time;print(int(time.time()*1000))')
echo "推回 v1 后 /api/v2 变 404 用了 $((t1-t0))ms（前一段是在等 Envoy 重连 ADS）"

# ---------- E. 单核 QPS ----------
say "E. 单核实测 QPS：Envoy 限 1 vCPU，客户端独立容器，HTTP/1.1 keep-alive，无 TLS"
bench() { docker run --rm --network "$NET" --cpus=2 -v "$ROOT/bench:/bench:ro" "$ALPINE" /bench/bench_linux -mode req "$@"; }
for c in 1 4; do
  for r in 1 2 3; do
    ( bench -c "$c" -d 8s -url "$BURL" ) &
    bp=$!
    sleep 4.5
    printf '  [并发 %s 第 %s 轮] envoy CPU=%s  ' "$c" "$r" "$(docker stats --no-stream --format '{{.CPUPerc}}' luban478-envoy)"
    wait $bp
  done
done

# ---------- F. 连接上限 ----------
say "F. 单实例连接上限：Envoy 的 fd 压到 1024，再一条条建连接"
start_envoy 1024
pub v1; sleep 1.5
docker exec luban478-envoy sh -c 'grep "open files" /proc/1/limits'
python3 - <<'PY'
import socket, time
conns, err, t0 = [], None, time.time()
for i in range(1, 1501):
    try:
        s = socket.create_connection(("127.0.0.1", 10000), timeout=0.5)
        s.sendall(b"GET /api/ok HTTP/1.1\r\nHost: gw\r\nConnection: keep-alive\r\n\r\n")
        s.settimeout(1.0)
        if not s.recv(64).startswith(b"HTTP/1.1 200"):
            err = "响应不是 200"; s.close(); break
        s.settimeout(None)
        conns.append(s)
    except Exception as e:
        err = repr(e); break
print("  成功建立 %d 条；第 %d 条起失败：%s（耗时 %.1fs）" % (len(conns), len(conns) + 1, err, time.time() - t0))
for c in conns:
    c.close()
PY
echo "  Envoy 累计接受的连接数：$(gstat listener.0.0.0.0_10000.downstream_cx_total)"

# ---------- G. 插件衰减 ----------
say "G. 插件衰减：同并发、同时长，挂一次 ext_authz（每请求多一跳 gRPC）"
start_envoy 65536
pub v1; sleep 1.5
echo "--- 无插件 ---"; bench -c 4 -d 8s -url "$BURL"
pub v6authz; sleep 1.5
echo "--- 挂 ext_authz ---"; bench -c 4 -d 8s -url "$BURL"
echo "  授权服务被调用 $(state | python3 -c 'import json,sys;print(json.load(sys.stdin)["authz_calls"])') 次"

# ---------- H. 回滚 ----------
say "H. 回滚：推回 v1，插件消失，QPS 回来"
pub v1; sleep 1.5
echo "--- 回滚后 ---"; bench -c 4 -d 8s -url "$BURL"

say "完"

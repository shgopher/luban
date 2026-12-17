#!/usr/bin/env bash
# CometBFT v0.38.26 四验证者测试网：4/4 出块 -> 停 1 台继续 -> 停 2 台停摆 -> 恢复后继续。
# 只使用临时目录，结束时杀掉全部节点并删除临时目录。
set -euo pipefail

ROOT="${1:-/tmp/luban2116-run}"
BASE_PORT="${BASE_PORT:-36650}"
VERSION="v0.38.26"
BIN_DIR="${COMETBFT_BIN_DIR:-/tmp/luban-bin-2116}"
BIN="$BIN_DIR/cometbft"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PIDS=()

cleanup() {
  for pid in "${PIDS[@]:-}"; do
    kill -9 "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  done
  # 兜底清掉同一次 run 的节点进程
  pkill -f "$BIN node --home $ROOT/node" 2>/dev/null || true
  rm -rf "$ROOT"
}
trap cleanup EXIT

if [ ! -x "$BIN" ]; then
  mkdir -p "$BIN_DIR"
  GOBIN="$BIN_DIR" GOPROXY="https://goproxy.cn,https://proxy.golang.org,direct" \
    /opt/homebrew/bin/go install "github.com/cometbft/cometbft/cmd/cometbft@$VERSION"
fi
echo "cometbft version: $("$BIN" version | head -1)"

rm -rf "$ROOT"
mkdir -p "$ROOT"
(cd "$ROOT" && "$BIN" testnet --v 4 --o "$ROOT" --populate-persistent-peers --starting-ip-address 127.0.0.1 >/dev/null)
python3 "$SCRIPT_DIR/patch_ports.py" "$ROOT" "$BASE_PORT" >/dev/null

rpc_port() { echo $((BASE_PORT + 7 + $1 * 10)); }

start_node() {
  local i="$1"
  local home="$ROOT/node$i"
  nohup "$BIN" node --home "$home" --proxy_app=kvstore --log_level=error \
    >"$ROOT/node$i.log" 2>&1 &
  PIDS[$i]=$!
}

height() {
  curl -s --max-time 1 "http://127.0.0.1:$(rpc_port "$1")/status" 2>/dev/null | \
    python3 -c 'import sys,json
try:
    d=json.load(sys.stdin)["result"]
    print(d["sync_info"]["latest_block_height"])
except Exception:
    print("down")'
}

wait_height_gt() {
  local port_node="$1" target="$2" tries="${3:-40}"
  for _ in $(seq 1 "$tries"); do
    local h
    h="$(height "$port_node")"
    if [ "$h" != "down" ] && [ "$h" -gt "$target" ] 2>/dev/null; then
      echo "$h"
      return 0
    fi
    sleep 0.25
  done
  echo "timeout"
  return 1
}

echo "== 1. 4/4 验证者在线，观察 node0 出块 =="
for i in 0 1 2 3; do start_node "$i"; done
sleep 1.5
H1="$(height 0)"; sleep 1.2; H2="$(height 0)"
echo "node0 height: ${H1} -> ${H2}"
[ "$H1" != "down" ] && [ "$H2" != "down" ] && [ "$H2" -gt "$H1" ]

echo "== 2. 停掉 node3（3/4 在线，>2/3 仍可提交） =="
kill -9 "${PIDS[3]}" 2>/dev/null || true
wait "${PIDS[3]}" 2>/dev/null || true
H3="$(height 0)"; sleep 1.2; H4="$(height 0)"
echo "node3=down, node0 height: ${H3} -> ${H4}"
[ "$H4" -gt "$H3" ]

echo "== 3. 再停掉 node2（2/4 在线，<=2/3 失去法定人数） =="
kill -9 "${PIDS[2]}" 2>/dev/null || true
wait "${PIDS[2]}" 2>/dev/null || true
sleep 0.8
H5="$(height 0)"; sleep 3.2; H6="$(height 0)"
echo "node2=down, node3=down, node0 height: ${H5} -> ${H6} (expect unchanged)"
[ "$H6" = "$H5" ]

echo "== 4. 恢复 node2、node3，链继续提交 =="
start_node 2
start_node 3
H7="$(wait_height_gt 0 "$H6" 60)"
echo "restored node0 height: ${H6} -> ${H7}"

echo "== 5. 失败路径 A：同一 home 下再启动一个 node0（端口/锁冲突） =="
"$BIN" node --home "$ROOT/node0" --proxy_app=kvstore --log_level=error >"$ROOT/dup.log" 2>&1 &
DUP=$!
sleep 1.2
if kill -0 "$DUP" 2>/dev/null; then
  echo "duplicate node: still running (unexpected)"
  kill -9 "$DUP" 2>/dev/null || true
  exit 1
fi
echo "duplicate node: exited (bind/lock conflict)"
grep -m1 -E "address already in use|Lock|lock" "$ROOT/dup.log" || head -2 "$ROOT/dup.log"

echo "== 6. 清理 =="
for pid in "${PIDS[@]:-}"; do
  kill -9 "$pid" 2>/dev/null || true
  wait "$pid" 2>/dev/null || true
done
sleep 0.5
echo "cleanup: stop all nodes, remove $ROOT"
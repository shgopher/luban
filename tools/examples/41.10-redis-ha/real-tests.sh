#!/bin/bash
# 41.10 正文全部实测数字的复跑脚本（Redis 8.10.2，macOS / Apple Silicon，APFS）
# 产出：① always vs everysec 吞吐；② RDB / 纯命令 AOF / 混合 的体积与加载耗时；
#       ③ AOF 重写耗时与 fork 耗时；④ repl-backlog 默认值；
#       ⑤ 从库冻结 3 秒时落后的字节数；⑥ 防脑裂拒写。
# 用法：./real-tests.sh
set -euo pipefail

# 先清场：上一轮异常退出可能残留守护进程（目录被删后它们会处于坏状态）
for p in 6402 6403 6405 6406 6407 6410 6411; do redis-cli -p $p shutdown nosave 2>/dev/null || true; done
sleep 0.5
R=/tmp/redis-4110-tests
rm -rf "$R"; mkdir -p "$R"

N=200000   # 灌入的 key 数；改这个数，体积与加载耗时按比例变

# ---------- ① AOF 三档吞吐（always vs everysec） ----------
# 两个实例必须各用一个目录：共用 --dir 会抢同一个 appendonlydir，第二个起不来
mkdir -p "$R/a6402" "$R/a6403"
redis-server --port 6402 --dir "$R/a6402" --appendonly yes --appendfsync always --save '' --daemonize yes
redis-server --port 6403 --dir "$R/a6403" --appendonly yes --appendfsync everysec --save '' --daemonize yes
sleep 0.5
echo "== ① always vs everysec（redis-benchmark，1 万条 SET，20 并发） =="
echo "-- appendfsync always --"
redis-benchmark -p 6402 -n 10000 -c 20 -t set -q
echo "-- appendfsync everysec --"
redis-benchmark -p 6403 -n 10000 -c 20 -t set -q
redis-cli -p 6402 shutdown nosave; redis-cli -p 6403 shutdown nosave

# ---------- ② RDB / 纯命令 AOF / 混合：体积与加载耗时 ----------
redis-server --port 6405 --dir "$R" --save '' --daemonize yes
sleep 0.5
# 精确灌 N 个 key：benchmark 的 -r 是随机 key，去重后条数每次不同；
# 用 --pipe 逐条写死，dbsize 才稳定，两轮体积读数才可比
seq 1 $N | awk '{printf "SET key:%d %-50s\r\n", $1, $1}' | redis-cli -p 6405 --pipe > /dev/null
KEYS=$(redis-cli -p 6405 dbsize)
echo "== ② 体积与加载耗时（dbsize=${KEYS}） =="

redis-cli -p 6405 bgsave > /dev/null; sleep 1.5
RDB_SIZE=$(stat -f%z "$R/dump.rdb")

# 混合 AOF：默认 aof-use-rdb-preamble yes，base 是 RDB 格式
redis-cli -p 6405 config set appendonly yes > /dev/null; sleep 1.5
MIX_SIZE=$(du -sk "$R/appendonlydir" | cut -f1)

# 纯命令 AOF：关掉 preamble 再重写（这次重写会真 fork，顺手量 fork 耗时）
redis-cli -p 6405 config set aof-use-rdb-preamble no > /dev/null
redis-cli -p 6405 bgrewriteaof > /dev/null; sleep 2.5
PURE_SIZE=$(du -sk "$R/appendonlydir" | cut -f1)
# fork 耗时要在重启前取：重启会把 INFO stats 清零
FORK=$(redis-cli -p 6405 info stats | grep latest_fork_usec | tr -d '\r')

# 加载耗时：重启后计时到 PONG；mode 取 rdb 或 aof
load_time() {
  redis-cli -p 6405 shutdown nosave
  case "$1" in
    rdb) redis-server --port 6405 --dir "$R" --save 3600 1 --daemonize yes ;;
    aof) redis-server --port 6405 --dir "$R" --appendonly yes --appendfsync everysec --daemonize yes ;;
  esac
  local t0=$(python3 -c 'import time; print(time.time())')
  until redis-cli -p 6405 ping > /dev/null 2>&1; do sleep 0.005; done
  local t1=$(python3 -c 'import time; print(time.time())')
  python3 -c "print(f'加载耗时 {float('"$t1"')-float('"$t0"'):.3f}s')"
}
echo "RDB 文件体积：${RDB_SIZE} B"
echo "混合 AOF 目录体积：${MIX_SIZE}KB（base 为 RDB 格式 + 增量）"
echo "纯命令 AOF 目录体积：${PURE_SIZE}KB"
echo "-- 用 RDB 启动 --"; load_time rdb
echo "== ③ 重写耗时与 fork 耗时（INFO 读数，重启前取） =="
echo "$FORK"
redis-cli -p 6405 config set appendonly yes > /dev/null; redis-cli -p 6405 config set aof-use-rdb-preamble yes > /dev/null
redis-cli -p 6405 bgrewriteaof > /dev/null; sleep 2
echo "-- 用混合 AOF 启动 --"; load_time aof
redis-cli -p 6405 shutdown nosave

# ---------- ④ repl-backlog 默认值 ----------
redis-server --port 6406 --dir "$R" --save '' --daemonize yes; sleep 0.5
echo "== ④ repl-backlog-size 默认值 =="
redis-cli -p 6406 config get repl-backlog-size
redis-cli -p 6406 shutdown nosave

# ---------- ⑤ 异步复制延迟窗口：从库卡 3 秒，offset 差涨多少 ----------
mkdir -p "$R/m6410" "$R/m6411"
redis-server --port 6410 --dir "$R/m6410" --appendonly no --save '' --daemonize yes
redis-server --port 6411 --dir "$R/m6411" --replicaof 127.0.0.1 6410 --save '' --daemonize yes
# 先灌 1 万条建立基线，等从库 ack 追上主库，再开始量「冻结期间的落后」
off_m() { redis-cli -p 6410 info replication | grep master_repl_offset | cut -d: -f2 | tr -d '\r'; }
off_s() { redis-cli -p 6410 info replication | grep '^slave0' | sed 's/.*offset=\([0-9]*\).*/\1/'; }
redis-benchmark -p 6410 -n 10000 -t set -P 16 -q > /dev/null
for i in $(seq 1 100); do [ "$(off_m)" = "$(off_s)" ] && break; sleep 0.2; done
echo "基线：master=$(off_m) slave0=$(off_s)"
redis-cli -p 6411 client pause 5000 > /dev/null          # 冻结从库 5 秒
redis-benchmark -p 6410 -n 100000 -t set -P 16 -q > /dev/null
M=$(redis-cli -p 6410 info replication | grep master_repl_offset | tr -d '\r' | cut -d: -f2)
# 从库被冻结时，它的 INFO 读不出「没处理到哪」；主库视角的 slave0 offset 才是它最后一次 ack 的位置
S=$(redis-cli -p 6410 info replication | grep '^slave0' | sed 's/.*offset=\([0-9]*\).*/\1/')
echo "== ⑤ 从库冻结 5 秒 + 10 万条写（同一时刻两侧读数） =="
echo "主库 master_repl_offset=${M}"
echo "主库视角 slave0 offset=${S}"
python3 -c "print(f'落后 {$M-$S} 字节')"
echo "-- 解冻后追平的 slave0（冻结 5s，等 6s 再读）--"; sleep 6
redis-cli -p 6410 info replication | grep slave0 | tr -d '\r'
redis-cli -p 6411 shutdown nosave; redis-cli -p 6410 shutdown nosave

# ---------- ⑥ 防脑裂拒写：从库在线能写，从库下线立刻拒写 ----------
mkdir -p "$R/m6406" "$R/m6407"
redis-server --port 6406 --dir "$R/m6406" --save '' --daemonize yes \
  --min-replicas-to-write 1 --min-replicas-max-lag 10
redis-server --port 6407 --dir "$R/m6407" --replicaof 127.0.0.1 6406 --save '' --daemonize yes
# 等从库真的 ack 上来（刚连上的从库要等一次全量 + 首次 ack，立刻写会被拒）
for i in $(seq 1 50); do
  redis-cli -p 6406 info replication | grep -q "state=online" && break
  sleep 0.2
done
sleep 1
echo "== ⑥ min-replicas-to-write = 1 的拒写行为 =="
echo '-- 从库在线 --'
redis-cli -p 6406 set probe 1 || true
echo '-- 从库下线（shutdown nosave） --'
redis-cli -p 6407 shutdown nosave
sleep 0.5
echo '-- 再写一次 --'
redis-cli -p 6406 set probe 2 || true
redis-cli -p 6406 shutdown nosave
echo "== 实测结束 =="

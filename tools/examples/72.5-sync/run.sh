#!/bin/sh
# 跑完整实验，原始输出落到 raw/。
# 前置：setup.sh 已成功执行（两容器 pgA/pgB 已建立流复制）。
set -e
PFX=luban725
A=$PFX-a
B=$PFX-b
DIR=${DIR:-$(cd "$(dirname "$0")" && pwd)}
SHARE=${SHARE:-/tmp/luban725-share}
RAW=$DIR/raw
LOCAL="host=/run/postgresql user=postgres dbname=postgres sslmode=disable"
CROSS="host=$B user=postgres dbname=postgres sslmode=disable"
mkdir -p $RAW

sql() { docker exec -u postgres $A psql -qAtc "$1"; }
# 毫秒时间戳：BusyBox/macOS 的 date 都没有 %N，用 python3 保证两边一致
nowms() { python3 -c 'import time;print(int(time.time()*1000))'; }
round() { # $1=synchronous_standby_names  $2=synchronous_commit
  sql "ALTER SYSTEM SET synchronous_standby_names='$1'" >/dev/null
  sql "ALTER SYSTEM SET synchronous_commit='$2'" >/dev/null
  sql "SELECT pg_reload_conf()" >/dev/null
  sleep 1
}

# ── 0 建 bench（远程 golang 容器里编译，再拷进两个 region 容器）
if [ ! -f $DIR/bench/bench-bin ]; then
  docker run --rm -v $DIR/bench:/src -w /src \
    -e GOPROXY=https://goproxy.cn,https://proxy.golang.org,direct \
    golang:1.27.1-bookworm sh -c 'go version; CGO_ENABLED=0 go build -mod=vendor -o bench-bin .' \
    > $RAW/01-build.txt 2>&1
fi
docker cp $DIR/bench/bench-bin $A:/tmp/bench >/dev/null
docker cp $DIR/bench/bench-bin $B:/tmp/bench >/dev/null
chmod +x $DIR/bench/bench-bin

# ── 1 链路：netem 40ms/侧 => RTT ≈ 80ms
{
  echo '$ docker exec pgA ping -c 5 pgB'
  docker exec $A ping -c 5 $B
  echo '$ psql -h pgB -c "select 1"（A 跨区连 B，含 \timing）'
  docker exec -u postgres $A psql -h $B -U postgres -Atc "select 1" -c "\\timing on" 2>&1 | tail -5
  echo '$ iperf 类带宽不测；本机只量 RTT'
} > $RAW/02-netem-rtt.txt 2>&1
docker exec -u postgres $A psql -h $B -U postgres -c "\timing on" -c "select 1" > $RAW/02b-cross-timing.txt 2>&1

# ── 2 提交延迟：只改复制模式，各 300 次单行 INSERT（本地连接）
round '' 'on'
docker exec -u postgres $A /tmp/bench -mode latency -n 300 -dsn "$LOCAL" > $RAW/03-lat-async.txt 2>&1
round '*' 'on'
docker exec -u postgres $A /tmp/bench -mode latency -n 300 -dsn "$LOCAL" > $RAW/04-lat-sync.txt 2>&1
round '*' 'remote_apply'
docker exec -u postgres $A /tmp/bench -mode latency -n 300 -dsn "$LOCAL" > $RAW/05-lat-remote-apply.txt 2>&1
round '' 'on'

# ── 3 异步复制的陈旧窗口：写侧在 A 本地，读侧在 B 本地（各自 unix socket）
sql "TRUNCATE t_stale" >/dev/null
docker exec -u postgres $A /tmp/bench -mode writerlog -n 200 -gap 10ms -dsn "$LOCAL" -file /tmp/share/commit.txt > $RAW/06-writer.log 2>&1 &
WPID=$!
docker exec -u postgres $B /tmp/bench -mode readlog -n 200 -dsn "$LOCAL" -file /tmp/share/seen.txt > $RAW/07-reader.log 2>&1
wait $WPID
{
  echo "# 每行: id  提交时刻(ns)  首次可见时刻(ns)"
  sort -n $SHARE/commit.txt > /tmp/c.txt
  sort -n $SHARE/seen.txt > /tmp/s.txt
  join /tmp/c.txt /tmp/s.txt | awk '{printf "%.1f\n", ($3-$2)/1e6}' | sort -n > /tmp/stale.txt
  echo "n=$(awk 'END{print NR}' /tmp/stale.txt) min=$(head -1 /tmp/stale.txt)ms p50=$(awk '{a[NR]=$1} END{print a[int(NR*0.5)+1]}' /tmp/stale.txt)ms p95=$(awk '{a[NR]=$1} END{print a[int(NR*0.95)+1]}' /tmp/stale.txt)ms max=$(tail -1 /tmp/stale.txt)ms"
  for S in 40 45 50 60; do
    hit=$(awk -v s=$S '$1<=s{c++} END{print c+0}' /tmp/stale.txt)
    tot=$(awk 'END{print NR}' /tmp/stale.txt)
    cov=$(awk -v h=$hit -v t=$tot 'BEGIN{printf "%.1f", 100*h/t}')
    echo "S=${S}ms 本地读覆盖率=${cov}%"
  done
} > $RAW/08-async-stale.txt 2>&1

# ── 4 突发写入：一个事务 20 万行，量副本追平耗时
sleep 3
echo "--- 空闲（突发前）pg_stat_replication ---" > $RAW/09-burst-insert.txt
docker exec -u postgres $A psql -x -c "SELECT state, sync_state, write_lag, flush_lag, replay_lag FROM pg_stat_replication;" >> $RAW/09-burst-insert.txt 2>&1
sql "CREATE TABLE IF NOT EXISTS t_burst(id bigserial primary key, v text)" >/dev/null
echo "--- 插入本身 ---" >> $RAW/09-burst-insert.txt
docker exec -u postgres $A psql -c "\timing on" -c "INSERT INTO t_burst(v) SELECT md5(g::text) FROM generate_series(1,200000) g;" >> $RAW/09-burst-insert.txt 2>&1
T0=$(nowms)
while :; do
  C=$(docker exec -u postgres $B psql -qAtc "SELECT count(*) FROM t_burst")
  [ "$C" -ge 200000 ] && break
  sleep 0.02
done
T1=$(nowms)
echo "replica caught up: n=$C after $(( T1-T0 )) ms（含 docker exec 轮询开销 20–40ms/次）" >> $RAW/09-burst-insert.txt
echo "--- 突发期间主库 pg_stat_replication ---" >> $RAW/09-burst-insert.txt
docker exec -u postgres $A psql -x -c "SELECT state, sync_state, write_lag, flush_lag, replay_lag FROM pg_stat_replication;" >> $RAW/09-burst-insert.txt 2>&1
sleep 2
echo "--- 空闲后 pg_stat_replication ---" >> $RAW/09-burst-insert.txt
docker exec -u postgres $A psql -x -c "SELECT state, sync_state, write_lag, flush_lag, replay_lag FROM pg_stat_replication;" >> $RAW/09-burst-insert.txt 2>&1

# ── 5 读路径：本地点查/count vs 跨区回源
docker exec -u postgres $A /tmp/bench -mode read -n 200 -dsn "$LOCAL" > $RAW/10-read-local.txt 2>&1
docker exec -u postgres $A /tmp/bench -mode read -n 200 -dsn "$CROSS" > $RAW/11-read-cross.txt 2>&1
docker exec -u postgres $B /tmp/bench -mode read -n 200 -dsn "$LOCAL" > $RAW/12-read-replica-local.txt 2>&1

# ── 6 写完之后立刻读：一个客户端待在 B 区，写 A 区主库，写完立刻轮询 B 区本地副本
#     单进程做，避免两个 docker exec 抢跑（共享文件方式试过，reader 会先于 writer 启动）
sql "TRUNCATE t_ryw" >/dev/null
docker exec -u postgres $B /tmp/bench -mode selfryw -n 100 -gap 20ms \
  -dsn "host=$A user=postgres dbname=postgres sslmode=disable" -replica "$LOCAL" \
  > $RAW/14-selfryw.txt 2>&1

# ── 7 版本与环境
{
  docker exec $A postgres --version
  docker exec $A sh -c 'cat /etc/alpine-release'
  docker exec $A uname -m
  docker version --format '{{.Server.Version}}'
  uname -sr
  nproc; free -m | head -2
} > $RAW/15-env.txt 2>&1

echo OK
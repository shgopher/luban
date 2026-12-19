#!/bin/sh
# 远程 Ubuntu 上的同一套实验：先建两容器，再跑原理版与生产版采样
set -e
DIR=/root/luban725
RAW=$DIR/raw-remote
SHARE=/tmp/luban725-share
mkdir -p $RAW $SHARE && chmod 777 $SHARE

echo "== 环境 ==" > $RAW/00-env.txt
uname -sr >> $RAW/00-env.txt
nproc >> $RAW/00-env.txt
docker version --format 'docker {{.Server.Version}}' >> $RAW/00-env.txt
df -h / | tail -1 >> $RAW/00-env.txt

echo "== 原理版（纯标准库，不需要数据库）==" > $RAW/16-principle.txt
docker run --rm -v $DIR/principle:/src -w /src golang:1.27.1-bookworm \
  sh -c 'gofmt -l main.go; go vet . && echo VET_OK; go run .' >> $RAW/16-principle.txt 2>&1

echo "== 建两容器 ==" > $RAW/17-setup.txt
SHARE=$SHARE sh $DIR/setup.sh >> $RAW/17-setup.txt 2>&1

echo "== 编译 bench（vendor 模式，不联网）==" > $RAW/01-build.txt
docker run --rm -v $DIR/bench:/src -w /src golang:1.27.1-bookworm \
  sh -c 'CGO_ENABLED=0 go build -mod=vendor -o /src/bench-bin . && echo BUILD_OK' >> $RAW/01-build.txt 2>&1
docker cp $DIR/bench/bench-bin luban725-a:/tmp/bench
docker cp $DIR/bench/bench-bin luban725-b:/tmp/bench

A=luban725-a; B=luban725-b
LOCAL="host=/run/postgresql user=postgres dbname=postgres sslmode=disable"
CROSS="host=$B user=postgres dbname=postgres sslmode=disable"
sql() { docker exec -u postgres $A psql -qAtc "$1"; }
round() {
  sql "ALTER SYSTEM SET synchronous_standby_names='$1'" >/dev/null
  sql "ALTER SYSTEM SET synchronous_commit='$2'" >/dev/null
  sql "SELECT pg_reload_conf()" >/dev/null
  sleep 1
}

echo '$ ping A->B' > $RAW/02-netem-rtt.txt
docker exec $A ping -c 5 $B >> $RAW/02-netem-rtt.txt 2>&1
echo '$ psql A->B 跨区往返' >> $RAW/02-netem-rtt.txt
docker exec -u postgres $A psql -h $B -U postgres -c '\timing on' -c 'select 1' >> $RAW/02-netem-rtt.txt 2>&1

round '' 'on'
docker exec -u postgres $A /tmp/bench -mode latency -n 300 -dsn "$LOCAL" > $RAW/03-lat-async.txt 2>&1
round '*' 'on'
docker exec -u postgres $A /tmp/bench -mode latency -n 300 -dsn "$LOCAL" > $RAW/04-lat-sync.txt 2>&1
round '*' 'remote_apply'
docker exec -u postgres $A /tmp/bench -mode latency -n 300 -dsn "$LOCAL" > $RAW/05-lat-remote-apply.txt 2>&1
round '' 'on'

sql "TRUNCATE t_stale" >/dev/null
docker exec -u postgres $A /tmp/bench -mode writerlog -n 200 -gap 10ms -dsn "$LOCAL" -file /tmp/share/commit.txt > $RAW/06-writer.log 2>&1 &
WPID=$!
docker exec -u postgres $B /tmp/bench -mode readlog -n 200 -dsn "$LOCAL" -file /tmp/share/seen.txt > $RAW/07-reader.log 2>&1
wait $WPID
{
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

docker exec -u postgres $A psql -c '\timing on' -c "INSERT INTO t_burst(v) SELECT md5(g::text) FROM generate_series(1,200000) g;" > $RAW/09-burst-insert.txt 2>&1
sleep 1
docker exec -u postgres $A psql -x -c "SELECT state, sync_state, write_lag, flush_lag, replay_lag FROM pg_stat_replication;" >> $RAW/09-burst-insert.txt 2>&1

docker exec -u postgres $A /tmp/bench -mode read -n 200 -dsn "$LOCAL" > $RAW/10-read-local.txt 2>&1
docker exec -u postgres $A /tmp/bench -mode read -n 200 -dsn "$CROSS" > $RAW/11-read-cross.txt 2>&1

sql "TRUNCATE t_ryw" >/dev/null
docker exec -u postgres $B /tmp/bench -mode selfryw -n 100 -gap 20ms \
  -dsn "host=$A user=postgres dbname=postgres sslmode=disable" > $RAW/14-selfryw.txt 2>&1

tar czf $DIR/raw-remote.tgz -C $DIR raw-remote
echo DONE
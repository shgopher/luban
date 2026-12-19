#!/usr/bin/env bash
# 61.2 生产版复现：在 Ubuntu + Docker 上起 Spark 3.5.10 standalone，
# 跑 groupByKey/reduceByKey、缓存、热点 key 与 join 策略对比，并解析 event log。
# 前置：Docker 可用；端口 31377/31380/31381 空闲；可用内存 >= 1.5G。
# 只操作 spark612-* 容器与 spark612-net 网络，不碰别的容器。
set -eu
cd "$(dirname "$0")"
IMG=apache/spark:3.5.10-python3
NET=spark612-net
WORK="$PWD"

mkdir -p events logs data
chmod 777 events
[ -f data/records.txt ] || python3 app/gen_data.py data/records.txt
[ -f data/skew.txt ]    || python3 app/gen_skew.py data/skew.txt
[ -f data/dim.txt ]     || python3 - <<'PY'
with open("data/dim.txt", "w") as f:
    for i in range(2000):
        f.write("key-%04d name-%d\n" % (i, i))
PY

docker network create "$NET" 2>/dev/null || true
docker rm -f spark612-master spark612-worker >/dev/null 2>&1 || true

echo "### 起 master / worker（worker 900m，1 core）"
docker run -d --name spark612-master --network "$NET" --network-alias spark612-master \
  -v "$WORK:/work" -v "$WORK/events:/tmp/spark-events" -w /work \
  -p 127.0.0.1:31380:31380 -p 31377:31377 \
  "$IMG" /opt/spark/bin/spark-class org.apache.spark.deploy.master.Master \
  --host spark612-master --port 31377 --webui-port 31380 >/dev/null
docker run -d --name spark612-worker --network "$NET" --network-alias spark612-worker \
  -v "$WORK:/work" -v "$WORK/events:/tmp/spark-events" -w /work \
  -e SPARK_WORKER_MEMORY=900m -e SPARK_WORKER_CORES=1 \
  -p 127.0.0.1:31381:31381 \
  "$IMG" /opt/spark/bin/spark-class org.apache.spark.deploy.worker.Worker \
  spark://spark612-master:31377 --webui-port 31381 >/dev/null
sleep 20
curl -s http://127.0.0.1:31380/ | grep -oE 'Alive Workers: [0-9]+' | head -1

SUBMIT="docker exec spark612-master /opt/spark/bin/spark-submit \
  --master spark://spark612-master:31377 --deploy-mode client \
  --executor-memory 512m --driver-memory 512m --conf spark.executor.cores=1 \
  --conf spark.eventLog.enabled=true --conf spark.eventLog.dir=/tmp/spark-events"

echo "### 1) groupByKey / reduceByKey / cache / 热点 key"
$SUBMIT /work/app/model_demo.py /work/data/records.txt /work/data/skew.txt > logs/model_demo.log 2>&1
grep -E '^JOB |^CACHE_' logs/model_demo.log

echo "### 2) join 策略 + 回滚"
$SUBMIT /work/app/join_only.py /work/data/records.txt /work/data/dim.txt > logs/join_only.log 2>&1
grep -E '^JOB ' logs/join_only.log

echo "### 3) 解析 event log"
for f in $(ls -t events/app-* | head -2); do
  echo "--- $f"
  python3 scripts/event_jobs.py "$f"
done
echo "### 完成；退场跑 ./teardown.sh"

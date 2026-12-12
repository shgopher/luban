#!/usr/bin/env bash
# 一键起 Spark 3.5.10 standalone 集群，跑通 WordCount + DataFrame + 三条失败路径。
# 前置：Docker 可用；端口 7077/8080/8081 空闲；内存 >= 1.5G 可用。
# 只操作本示例的 spark-master / spark-worker 容器与 spark-net 网络，不碰别的容器。
set -u
cd "$(dirname "$0")"
IMG=apache/spark:3.5.10-python3
NET=spark-net
MNT="$PWD:/work"

echo "### 装：拉镜像（钉死版本，不用 latest）"
docker pull "$IMG" | tail -3

echo "### 起：建网络 + master + worker"
docker network create "$NET" 2>/dev/null || true
docker rm -f spark-master spark-worker >/dev/null 2>&1 || true
docker run -d --name spark-master --network "$NET" --network-alias spark-master \
  -v "$MNT" -w /work -p 127.0.0.1:8080:8080 -p 7077:7077 \
  "$IMG" /opt/spark/bin/spark-class org.apache.spark.deploy.master.Master \
  --host spark-master --port 7077 --webui-port 8080 >/dev/null
docker run -d --name spark-worker --network "$NET" --network-alias spark-worker \
  -v "$MNT" -w /work -e SPARK_WORKER_MEMORY=900m -e SPARK_WORKER_CORES=1 \
  -p 127.0.0.1:8081:8081 \
  "$IMG" /opt/spark/bin/spark-class org.apache.spark.deploy.worker.Worker \
  spark://spark-master:7077 --webui-port 8081 >/dev/null
echo "等 master/worker 互相注册（约 20 秒）…"
sleep 20
curl -s http://127.0.0.1:8080/ | grep -oE 'Alive Workers: [0-9]+' | head -1

echo "### 连：确认版本与集群地址"
docker exec spark-master /opt/spark/bin/spark-submit --version 2>&1 | grep -E 'version 3|Scala version'

echo "### 验 1：WordCount（提交到 spark:// 集群）"
docker exec spark-master /opt/spark/bin/spark-submit \
  --master spark://spark-master:7077 --deploy-mode client \
  --executor-memory 512m --driver-memory 512m --conf spark.executor.cores=1 \
  /work/app/wordcount.py /work/data/words.txt 2>&1 | grep WORDCOUNT

echo "### 验 2：DataFrame + Spark SQL"
docker exec spark-master /opt/spark/bin/spark-submit \
  --master spark://spark-master:7077 --deploy-mode client \
  --executor-memory 512m --driver-memory 512m --conf spark.executor.cores=1 \
  /work/app/dataframe.py /work/data/words.txt 2>&1 | grep -E '^(root| \|--|=== |DF\t)'

echo "### 失败 1：连错 master（SparkIllegalArgumentException 以外的真实报错）"
timeout 60 docker exec spark-master /opt/spark/bin/spark-submit \
  --master spark://no-such-master:7077 --deploy-mode client \
  --executor-memory 512m --driver-memory 512m \
  /work/app/wordcount.py /work/data/words.txt 2>&1 | grep -E 'Failed to connect|UnknownHostException' | head -2

echo "### 失败 2：输入文件不存在"
docker exec spark-master /opt/spark/bin/spark-submit \
  --master spark://spark-master:7077 --deploy-mode client \
  --executor-memory 512m --driver-memory 512m \
  /work/app/wordcount.py /work/data/nope.txt 2>&1 | grep -E 'Input path does not exist' | head -1

echo "### 失败 3：driver 内存给太小（低于 Spark 3.5 的 450MiB 下限）"
docker exec spark-master /opt/spark/bin/spark-submit \
  --master spark://spark-master:7077 --deploy-mode client \
  --executor-memory 256m --driver-memory 256m \
  /work/app/wordcount.py /work/data/words.txt 2>&1 | grep -E 'INVALID_DRIVER_MEMORY' | head -1

echo "### 完成。退场请跑 ./teardown.sh"

#!/usr/bin/env bash
# 61.1 生产版一键复现：单容器 Hadoop 3.4.1，HDFS + YARN + MapReduce
# 用法：bash scripts/run.sh   （可用 RAW_DIR=/tmp/raw-test 指定回显输出目录）
set -euo pipefail

cd "$(dirname "$0")/.."
ROOT="$PWD"
RAW_DIR="${RAW_DIR:-$ROOT/raw}"
mkdir -p "$RAW_DIR" "$ROOT/bin"
NAME="luban611-hadoop"

cleanup() {
  docker rm -f "$NAME" >/dev/null 2>&1 || true
}
trap cleanup EXIT

cleanup
docker run -d --name "$NAME" --user root --entrypoint bash \
  -v "$ROOT:/work" \
  -p 127.0.0.1:9870:9870 -p 127.0.0.1:8088:8088 \
  -e HADOOP_LOG_DIR=/tmp/hadoop-logs \
  -e HDFS_NAMENODE_USER=root -e HDFS_DATANODE_USER=root -e HDFS_SECONDARYNAMENODE_USER=root \
  -e YARN_RESOURCEMANAGER_USER=root -e YARN_NODEMANAGER_USER=root \
  --memory=2400m --cpus=3 \
  apache/hadoop:3.4.1 -c 'sleep infinity' >/dev/null

docker exec "$NAME" bash -c '
set -e
cp /work/config/*.xml /opt/hadoop/etc/hadoop/
cat >> /opt/hadoop/etc/hadoop/hadoop-env.sh <<EOF
export HADOOP_HEAPSIZE=192
export HDFS_NAMENODE_OPTS="-Xms64m -Xmx192m"
export HDFS_DATANODE_OPTS="-Xms64m -Xmx192m"
export YARN_RESOURCEMANAGER_OPTS="-Xms64m -Xmx192m"
export YARN_NODEMANAGER_OPTS="-Xms64m -Xmx192m"
EOF
mkdir -p /data/tmp /data/nn /data/dn /tmp/hadoop-logs /tmp/raw
hdfs namenode -format -force >/tmp/format.log 2>&1
hdfs --daemon start namenode
hdfs --daemon start datanode
yarn --daemon start resourcemanager
yarn --daemon start nodemanager
'
sleep 30

echo "== YARN 节点 =="
ready=0
for _ in $(seq 1 12); do
  out="$(docker exec "$NAME" bash -c 'yarn node -list 2>/dev/null | tail -4' || true)"
  if printf '%s' "$out" | grep -q RUNNING; then
    printf '%s\n' "$out" > "$RAW_DIR/status.txt"
    printf '%s\n' "$out"
    ready=1
    break
  fi
  sleep 10
done
if [ "$ready" -ne 1 ]; then
  echo "YARN NodeManager 未就绪，退出" >&2
  exit 1
fi

echo "== 验 1：12 词 WordCount =="
docker exec "$NAME" bash -c '
set -e
{
  echo "## hadoop version"
  hadoop version | head -2
  echo "## hdfs put + ls"
  hdfs dfs -mkdir -p /input
  hdfs dfs -put -f /work/data/words.txt /input/words.txt
  hdfs dfs -ls -h /input
  echo "## fsck"
  hdfs fsck /input/words.txt -files -blocks 2>/dev/null | grep -E "bytes|block|Status|replication" | head -8
  echo "## wordcount small"
  hadoop jar /opt/hadoop/share/hadoop/mapreduce/hadoop-mapreduce-examples-3.4.1.jar wordcount /input/words.txt /output/words 2>&1 | grep -E "Job job_|completed|Counters:|File System Counters|HDFS: Number|Map input|Map output|Reduce input|Reduce output|Spilled|Combine|Bytes Read|Bytes Written" | head -40
  echo "## output"
  hdfs dfs -cat /output/words/part-r-00000
} > /tmp/raw/production-small.txt 2>&1
'
docker cp "$NAME:/tmp/raw/production-small.txt" "$RAW_DIR/production-small.txt"

echo "== 验 2：7.2MB 无 combiner Streaming WordCount =="
docker run --rm -v "$ROOT:/work" -w /work/stream -e CGO_ENABLED=0 -e GOCACHE=/tmp/gocache \
  golang:1.27.1-bookworm bash -c 'gofmt -w .; go build -o /work/bin/stream .'
docker exec "$NAME" bash -c '
set -e
cp /work/bin/stream /tmp/stream && chmod +x /tmp/stream
seq 400000 | awk "{print \"hello spark hello\"}" > /tmp/io-input.txt
hdfs dfs -put -f /tmp/io-input.txt /input/io-input.txt
{
  echo "## input io-input.txt"
  ls -l /tmp/io-input.txt
  hdfs dfs -ls -h /input/io-input.txt
  echo "## streaming wordcount (no combiner)"
  hadoop jar /opt/hadoop/share/hadoop/tools/lib/hadoop-streaming-3.4.1.jar \
    -D mapreduce.task.io.sort.mb=8 -D mapreduce.job.reduces=1 \
    -D stream.num.map.output.key.fields=1 \
    -files /tmp/stream -mapper "/tmp/stream map" -reducer "/tmp/stream reduce" \
    -input /input/io-input.txt -output /output/io-stream-words 2>&1 \
    | grep -E "Job job_|completed|Counters:|File System Counters|HDFS: Number|Map input|Map output|Reduce input|Reduce output|Spilled|Merged Map|Bytes Read|Bytes Written|FILE: Number" | head -50
  echo "## output"
  hdfs dfs -cat /output/io-stream-words/part-* | head
} > /tmp/raw/production-io.txt 2>&1
'
docker cp "$NAME:/tmp/raw/production-io.txt" "$RAW_DIR/production-io.txt"

echo "== 失败路径 =="
docker exec "$NAME" bash -c '
{
  echo "## failure 1: output dir exists"
  hadoop jar /opt/hadoop/share/hadoop/mapreduce/hadoop-mapreduce-examples-3.4.1.jar wordcount /input/words.txt /output/words 2>&1 | grep -E "Exception|already exists" | head -4
  echo "EXIT=${PIPESTATUS[0]}"
  echo "## failure 2: input missing"
  hadoop jar /opt/hadoop/share/hadoop/mapreduce/hadoop-mapreduce-examples-3.4.1.jar wordcount /input/no-such-file /output/missing-in 2>&1 | grep -E "Exception|does not exist" | head -4
  echo "EXIT=${PIPESTATUS[0]}"
} > /tmp/raw/production-failures.txt 2>&1
' || true
docker cp "$NAME:/tmp/raw/production-failures.txt" "$RAW_DIR/production-failures.txt"

echo "完成；原始回显在 $RAW_DIR/，容器将在退出时删除。"
#!/usr/bin/env bash
# 62.2 生产版：本地 Docker 起 Flink 1.20.6 会话集群，跑通三种窗口 + 两条失败路径。
# 跑完执行 ./teardown.sh 清场。
set -euo pipefail
cd "$(dirname "$0")"
RAW=raw.txt
: > "$RAW"

echo "== 环境 ==" | tee -a "$RAW"
{
  uname -srm
  docker version --format 'Docker Engine {{.Server.Version}}'
  docker run --rm flink:1.20.6-scala_2.12-java11 flink --version 2>/dev/null | head -2
  docker run --rm -e GO111MODULE=off -v "$PWD/principle:/w" -w /w golang:1.27.1-bookworm go version
} 2>&1 | tee -a "$RAW"

echo "== 原理版 Go：远程/本地 Docker golang:1.27.1-bookworm ==" | tee -a "$RAW"
docker run --rm -v "$PWD/principle:/w" -w /w -e GO111MODULE=off golang:1.27.1-bookworm go run main.go 2>&1 \
  | tee -a "$RAW"

echo "== 构建带 JDK 的 Flink 镜像 ==" | tee -a "$RAW"
docker build -t luban622-flink:1.20.6 . >/dev/null

echo "== 起 Flink 1.20.6 会话集群 ==" | tee -a "$RAW"
docker network create luban622-net >/dev/null 2>&1 || true
docker rm -f luban622-jobmanager luban622-taskmanager >/dev/null 2>&1 || true
docker run -d --name luban622-jobmanager --network luban622-net --network-alias luban622-jobmanager \
  -p 127.0.0.1:8081:8081 -v "$PWD:/work" \
  -e FLINK_PROPERTIES="jobmanager.rpc.address: luban622-jobmanager
jobmanager.memory.process.size: 704m
parallelism.default: 1" luban622-flink:1.20.6 jobmanager >/dev/null
docker run -d --name luban622-taskmanager --network luban622-net --network-alias luban622-taskmanager \
  -v "$PWD:/work" \
  -e FLINK_PROPERTIES="jobmanager.rpc.address: luban622-jobmanager
taskmanager.memory.process.size: 1024m
taskmanager.numberOfTaskSlots: 1
taskmanager.memory.managed.size: 256m" luban622-flink:1.20.6 taskmanager >/dev/null

for _ in $(seq 1 40); do
  if curl -s --noproxy '*' http://127.0.0.1:8081/overview | grep -q '"taskmanagers":1'; then break; fi
  sleep 3
done
curl -s --noproxy '*' http://127.0.0.1:8081/overview | tee -a "$RAW"; echo

echo "== 编译 SqlRunner / LatenessJob ==" | tee -a "$RAW"
docker exec luban622-jobmanager bash -c \
  'cd /work/production && rm -rf classes jobs.jar && mkdir -p classes && javac -cp "/opt/flink/lib/*" -d classes SqlRunner.java LatenessJob.java && jar cf jobs.jar -C classes .'

run_sql() {
  echo "== SQL：$1 ==" | tee -a "$RAW"
  docker exec luban622-jobmanager flink run -c SqlRunner /work/production/jobs.jar "/work/production/sql/$1" 2>&1 \
    | grep -v -E 'WARNING|^$|Job has been submitted' | tee -a "$RAW"
}
run_sql 01_tumble.sql
run_sql 02_hop.sql
run_sql 03_session.sql
run_sql fail_watermark_0.sql
run_sql fail_session_no_partition.sql

for d in 0 5; do
  echo "== DataStream LatenessJob：allowedLateness=${d}s ==" | tee -a "$RAW"
  before=$(docker logs luban622-taskmanager 2>&1 | wc -l | tr -d ' ')
  docker exec luban622-jobmanager flink run -c LatenessJob /work/production/jobs.jar "$d" >/dev/null 2>&1
  sleep 2
  docker logs luban622-taskmanager 2>&1 | tail -n +$((before + 1)) | grep -E 'WINDOW|LATE' | tee -a "$RAW"
done

echo "== 跑完：./teardown.sh 清场 ==" | tee -a "$RAW"

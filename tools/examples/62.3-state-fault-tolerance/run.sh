#!/usr/bin/env bash
# 62.3 状态管理与容错：一条命令复跑「装 → 起 → 原理版 → 生产版恢复 → savepoint 回滚 → 两条失败路径」。
# 退场用 ./teardown.sh；只碰 luban623-* 的容器 / 网络 / 卷和 flink-state:1.20.6 镜像。
set -uo pipefail
cd "$(dirname "$0")"

IMAGE=flink-state:1.20.6
NET=luban623-net
VOL=luban623-ckp
JM=luban623-jm
TM=luban623-tm
TM2=luban623-tm2
PORT=18081
API="http://127.0.0.1:$PORT"

say() { printf '\n$ %s\n' "$*"; }
jid() {
  curl -s --noproxy '*' "$API/jobs/overview" \
    | python3 -c 'import json,sys; js=[j["jid"] for j in json.load(sys.stdin)["jobs"] if j["state"]=="RUNNING"]; print(js[0] if js else "")'
}

# ── 原理版（不需要 Docker 之外的任何依赖） ──────────────────────────────
say "原理版：go build && ./demo"
if command -v go >/dev/null 2>&1; then
  (cd principle && go build -o /tmp/luban623-demo . && /tmp/luban623-demo)
else
  docker run --rm --network none -v "$PWD:/work" -w /work/principle \
    -e GOFLAGS=-mod=mod -e GOCACHE=/tmp/gocache golang:1.27.1-bookworm \
    sh -c 'go build -o /tmp/demo . && /tmp/demo'
fi

# ── 装 ───────────────────────────────────────────────────────────────
say "docker pull flink:1.20.6-scala_2.12-java11"
docker pull flink:1.20.6-scala_2.12-java11 | tail -1

say "docker build -t $IMAGE ."
docker build -t "$IMAGE" . | tail -1

# ── 起 ───────────────────────────────────────────────────────────────
say "docker network create $NET && docker volume create $VOL"
docker network create "$NET" 2>/dev/null || echo "网络已存在"
docker volume rm "$VOL" >/dev/null 2>&1 || true
docker volume create "$VOL"

say "docker run -d --name $JM ..."
docker run -d --name "$JM" --network "$NET" --network-alias "$JM" \
  -p "127.0.0.1:$PORT:8081" \
  -v "$PWD:/work" -v "$VOL":/ckp \
  -e FLINK_PROPERTIES="jobmanager.rpc.address: $JM
jobmanager.memory.process.size: 704m
parallelism.default: 1
state.checkpoints.dir: file:///ckp/checkpoints
state.savepoints.dir: file:///ckp/savepoints" \
  "$IMAGE" jobmanager

say "docker run -d --name $TM ..."
docker run -d --name "$TM" --network "$NET" --network-alias "$TM" \
  -v "$PWD:/work" -v "$VOL":/ckp \
  -e FLINK_PROPERTIES="jobmanager.rpc.address: $JM
taskmanager.memory.process.size: 1024m
taskmanager.numberOfTaskSlots: 1
taskmanager.memory.managed.fraction: 0.2" \
  "$IMAGE" taskmanager

say "等 JM 的 REST /overview 出现 taskmanagers:1（这台 1 核机器约 40–70 秒）"
for i in $(seq 1 40); do
  if curl -s --noproxy '*' "$API/overview" | grep -q '"taskmanagers":1'; then
    echo "就绪：第 $((i * 5)) 秒"; break
  fi
  sleep 5
done
curl -s --noproxy '*' "$API/overview"; echo

# ── 编译作业 ─────────────────────────────────────────────────────────
say "编译 CounterJob.java"
docker exec "$JM" bash -c \
  'cd /work/app && rm -rf classes && mkdir -p classes && javac -cp "/opt/flink/lib/*" -d classes CounterJob.java && jar cf counter.jar -C classes . && ls -l counter.jar'

# ── 提交 v1 ──────────────────────────────────────────────────────────
say "flink run v1（interval=5000ms, timeout=60000ms, ckp=file:///ckp/checkpoints）"
docker exec "$JM" flink run -d -c demo.CounterJob /work/app/counter.jar \
  --input /work/data/events.txt --interval 5000 --timeout 60000 \
  --ckp file:///ckp/checkpoints --version v1 2>&1 | tail -1
sleep 15
JID=$(jid); echo "作业 ID：$JID"
curl -s --noproxy '*' "$API/jobs/$JID/checkpoints" | head -c 300; echo

say "杀 TM 前最后几行（看 offset 与计数）"
docker logs "$TM" 2>&1 | grep -E 'SOURCE snapshot|SOURCE emitted|OUT> (COUNT|STATE)' | tail -5

# ── 失败路径一：杀 TM 看恢复 ─────────────────────────────────────────
say "docker kill $TM && sleep 5 && docker start $TM"
docker kill "$TM" >/dev/null
sleep 5
docker logs "$JM" 2>&1 | grep -E "switched from state RUNNING to RESTARTING|Restoring job $JID" | tail -3
docker start "$TM" >/dev/null

say "等 TM 重新注册并恢复（1 核机器约 3 分钟；期间 JM 会重试 NoResourceAvailable）"
for i in $(seq 1 60); do
  if docker logs "$TM" 2>&1 | grep -q 'SOURCE restored offset='; then
    echo "恢复完成：第 $((i * 5)) 秒"; break
  fi
  sleep 5
done
docker logs "$TM" 2>&1 | grep -E 'SOURCE restored offset=|last checkpoint id|OUT> (COUNT|STATE)' | tail -8

# ── 可退：savepoint → v2（故意写错）→ 回滚 v1 ────────────────────────
say "flink savepoint $JID file:///ckp/savepoints/v1"
docker exec "$JM" flink savepoint "$JID" file:///ckp/savepoints/v1 2>&1 | grep -E 'Savepoint completed'
SP=$(docker exec "$JM" sh -c 'ls -d /ckp/savepoints/v1/savepoint-* | tail -1')
echo "savepoint：$SP"

say "flink cancel $JID"
docker exec "$JM" flink cancel "$JID" 2>&1 | tail -1

say "从 savepoint 起 v2（输出故意 +1000）"
docker exec "$JM" flink run -d -s "file://$SP" -c demo.CounterJob /work/app/counter.jar \
  --input /work/data/events.txt --interval 5000 --timeout 60000 \
  --ckp file:///ckp/checkpoints --version v2 2>&1 | tail -1
sleep 12
JID2=$(jid); echo "v2 作业 ID：$JID2"
docker logs "$TM" 2>&1 | grep -E 'SOURCE restored offset=|OUT> (COUNT|STATE)' | tail -5
docker exec "$JM" flink cancel "$JID2" 2>&1 | tail -1

say "从同一个 savepoint 回滚 v1（计数不带 +1000）"
docker exec "$JM" flink run -d -s "file://$SP" -c demo.CounterJob /work/app/counter.jar \
  --input /work/data/events.txt --interval 5000 --timeout 60000 \
  --ckp file:///ckp/checkpoints --version v1 2>&1 | tail -1
sleep 12
JID3=$(jid); echo "v1 回滚作业 ID：$JID3"
docker logs "$TM" 2>&1 | grep -E 'SOURCE restored offset=|OUT> (COUNT|STATE)' | tail -5
docker exec "$JM" flink cancel "$JID3" 2>&1 | tail -1

# ── 失败路径二：checkpoint 目录只读 ──────────────────────────────────
say "失败目录只读：chmod 555 /ckp/readonly 后提交"
docker exec "$TM" bash -c 'mkdir -p /ckp/readonly && chmod 555 /ckp/readonly'
docker exec "$JM" flink run -d -c demo.CounterJob /work/app/counter.jar \
  --input /work/data/events.txt --interval 5000 --timeout 15000 \
  --ckp file:///ckp/readonly/ckp --version v1 2>&1 \
  | grep -E 'ProgramInvocationException|Failed to create directory for shared state' | head -3

# ── 失败路径三：checkpoint 目录不共享 ────────────────────────────────
say "失败目录不共享：--ckp file:///tmp/ckp，换一台 TM 后恢复"
docker exec "$JM" flink run -d -c demo.CounterJob /work/app/counter.jar \
  --input /work/data/events.txt --interval 5000 --timeout 30000 \
  --ckp file:///tmp/ckp --version v1 2>&1 | tail -1
sleep 15
JID4=$(jid); echo "不共享作业 ID：$JID4"

docker run -d --name "$TM2" --network "$NET" --network-alias "$TM2" \
  -v "$PWD:/work" -v "$VOL":/ckp \
  -e FLINK_PROPERTIES="jobmanager.rpc.address: $JM
taskmanager.memory.process.size: 1024m
taskmanager.numberOfTaskSlots: 1
taskmanager.memory.managed.fraction: 0.2" \
  "$IMAGE" taskmanager >/dev/null
for i in $(seq 1 40); do
  n=$(curl -s --noproxy '*' "$API/taskmanagers" \
    | python3 -c 'import json,sys;print(len(json.load(sys.stdin)["taskmanagers"]))')
  if [ "$n" -ge 2 ]; then echo "第二台 TM 已注册：第 $((i * 5)) 秒"; break; fi
  sleep 5
done

say "杀掉原 TM（状态文件留在它自己的 /tmp 里，新 TM 上没有）"
docker rm -f "$TM" >/dev/null
sleep 20
docker logs "$JM" 2>&1 | grep -E 'Restoring job|FileNotFoundException|Could not restore keyed state backend|switched from state FAILING to FAILED' | tail -8

echo
echo "跑完了。清理：./teardown.sh"
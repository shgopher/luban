#!/usr/bin/env bash
# 62.0 Flink 上手：一条命令跑完「装 → 起 → 连 → 验 1–4 → 三条失败路径」，回显逐段打印。
# 退场用 ./teardown.sh；本脚本只碰 flink-* 的容器、网络、卷，不动别的容器。
set -uo pipefail
cd "$(dirname "$0")"

IMAGE=flink-py:1.20.6
NET=flink-net
VOL=flink-ckp
JID=""

say() { printf '\n$ %s\n' "$*"; }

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

say "docker run -d --name flink-jobmanager ..."
docker run -d --name flink-jobmanager --network "$NET" --network-alias flink-jobmanager \
  -p 127.0.0.1:8081:8081 \
  -v "$PWD:/work" -v "$VOL":/ckp \
  -e FLINK_PROPERTIES="jobmanager.rpc.address: flink-jobmanager
jobmanager.memory.process.size: 704m
parallelism.default: 1
state.checkpoints.dir: file:///ckp/checkpoints
state.savepoints.dir: file:///ckp/savepoints" \
  "$IMAGE" jobmanager

say "docker run -d --name flink-taskmanager ..."
docker run -d --name flink-taskmanager --network "$NET" --network-alias flink-taskmanager \
  -v "$PWD:/work" -v "$VOL":/ckp \
  -e FLINK_PROPERTIES="jobmanager.rpc.address: flink-jobmanager
taskmanager.memory.process.size: 1024m
taskmanager.numberOfTaskSlots: 1
taskmanager.memory.managed.size: 0" \
  "$IMAGE" taskmanager

# ── 连 ───────────────────────────────────────────────────────────────
say "等 JobManager 的 REST 端口就绪 + TaskManager 注册（这台 1 核机器约 40–70 秒）"
for i in $(seq 1 30); do
  if curl -s --noproxy '*' http://127.0.0.1:8081/overview | grep -q '"taskmanagers":1'; then
    echo "就绪：第 $((i * 5)) 秒"; break
  fi
  sleep 5
done
sleep 10

say "docker exec flink-jobmanager flink --version"
docker exec flink-jobmanager flink --version 2>/dev/null | head -1

say "curl -s http://127.0.0.1:8081/overview"
curl -s --noproxy '*' http://127.0.0.1:8081/overview; echo

# ── 编译作业 ─────────────────────────────────────────────────────────
say "docker exec flink-jobmanager bash -c 'cd /work/app && javac -cp \"/opt/flink/lib/*\" -d classes CounterJob.java && jar cf counter.jar -C classes .'"
docker exec flink-jobmanager bash -c \
  'cd /work/app && javac -cp "/opt/flink/lib/*" -d classes CounterJob.java && jar cf counter.jar -C classes . && ls -l counter.jar'

# ── 验 1：提交作业看计数 ─────────────────────────────────────────────
say "docker exec -d flink-jobmanager python3 /work/app/feeder.py"
docker exec -d flink-jobmanager python3 /work/app/feeder.py
sleep 2

say "docker exec flink-jobmanager flink run -d -c CounterJob /work/app/counter.jar"
docker exec flink-jobmanager flink run -d -c CounterJob /work/app/counter.jar 2>&1 | tail -1

say "等 20 秒后看 TaskManager 日志里的输出（每行「词 + 当前次数」）"
sleep 20
docker logs flink-taskmanager 2>&1 | grep -E '^(hello|spark|flink|world)' | tail -6

JID=$(curl -s --noproxy '*' http://127.0.0.1:8081/jobs/overview \
  | python3 -c 'import json,sys;print([j["jid"] for j in json.load(sys.stdin)["jobs"] if j["state"]=="RUNNING"][0])')
echo "作业 ID：$JID"

# ── 验 2：checkpoint 落盘 ────────────────────────────────────────────
say "curl -s http://127.0.0.1:8081/jobs/$JID/checkpoints"
curl -s --noproxy '*' http://127.0.0.1:8081/jobs/"$JID"/checkpoints | head -c 300; echo

say "docker exec flink-jobmanager bash -c 'd=\$(ls -d /ckp/checkpoints/$JID/chk-* | tail -1); ls -l \$d'"
docker exec flink-jobmanager bash -c "d=\$(ls -d /ckp/checkpoints/$JID/chk-* | tail -1); echo \$d; ls -l \$d"

# ── 验 3：杀掉 TaskManager，看作业从 checkpoint 恢复 ─────────────────
say "docker kill flink-taskmanager && docker start flink-taskmanager（模拟一台 worker 猝死）"
docker logs flink-taskmanager 2>&1 | grep -E '^(hello|spark|flink|world)' | tail -2
docker kill flink-taskmanager
docker start flink-taskmanager

say "等 45 秒后看恢复日志与恢复后的计数"
sleep 45
docker logs flink-taskmanager 2>&1 | grep -iE 'Starting to restore from state handle' | tail -1
docker logs flink-taskmanager 2>&1 | grep -E '^(hello|spark|flink|world)' | tail -4

# ── 验 4：savepoint → 停 → 从 savepoint 恢复 ─────────────────────────
say "docker exec flink-jobmanager flink savepoint $JID file:///ckp/savepoints"
SP=$(docker exec flink-jobmanager flink savepoint "$JID" file:///ckp/savepoints 2>&1 \
  | grep -o '/ckp/savepoints/savepoint-[^ ]*' | tail -1)
echo "savepoint：$SP"

say "docker exec flink-jobmanager flink cancel $JID"
docker exec flink-jobmanager flink cancel "$JID" 2>&1 | tail -1

say "flink run -s $SP -c CounterJob /work/app/counter.jar"
docker exec flink-jobmanager flink run -d -s "file://$SP" -c CounterJob /work/app/counter.jar 2>&1 | tail -1

say "等 20 秒后看从 savepoint 恢复后的计数（不归零）"
sleep 20
docker logs flink-taskmanager --since "$(date -d '-25 seconds' '+%Y-%m-%dT%H:%M:%S')" 2>&1 \
  | grep -E '^(hello|spark|flink|world)' | head -4

# ── 三条失败路径 ─────────────────────────────────────────────────────
say "失败一：集群没起就 flink list（Connection refused）"
docker run --rm --entrypoint flink "$IMAGE" list 2>&1 | grep -E 'Failed to retrieve|Connection refused' | head -2

say "失败二：checkpoint 目录不可写（作业初始化就失败）"
docker exec flink-jobmanager flink run -d -Dstate.checkpoints.dir=file:///data/ckp \
  -c CounterJob /work/app/counter.jar 2>&1 | grep -E 'Failed to create directory' | head -2

say "失败三：TaskManager 内存给小了（启动前直接被拒）"
docker run --rm --network "$NET" -e FLINK_PROPERTIES="jobmanager.rpc.address: flink-jobmanager
taskmanager.memory.process.size: 512m" "$IMAGE" taskmanager 2>&1 \
  | grep -E 'exceed configured Total Flink Memory' | head -1

echo
echo "跑完了。清理：./teardown.sh"

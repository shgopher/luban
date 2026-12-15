#!/bin/sh
# 生产版：真实 Docker Swarm 单体调度 + 两条失败路径 + 可退
# 只创建/删除本脚本以 luban122- 开头的对象；不碰其它服务。
set -eu
P=luban122
created_swarm=0
if [ "$(docker info --format '{{.Swarm.LocalNodeState}}')" = inactive ]; then
  docker swarm init >/dev/null 2>&1
  created_swarm=1
fi

echo "== 起点 =="
docker version --format 'Docker {{.Server.Version}}'
docker info --format 'SWARM={{.Swarm.LocalNodeState}} NODES={{.Swarm.Nodes}}'

echo "== 正常放置 =="
docker service create -d --name "$P-ok" --replicas 3 --constraint 'node.role==manager' \
  --reserve-cpu 0.2 --limit-cpu 0.5 busybox:1.36 sleep 3600 >/dev/null 2>&1 || true
sleep 2
docker service ps --filter 'desired-state=running' "$P-ok" --format '{{.CurrentState}}' | awk '{print $1}' | sort | uniq -c | awk '{print $2"="$1}'
docker service inspect "$P-ok" --format 'replicas={{.Spec.Mode.Replicated.Replicas}} reserve_cpu={{.Spec.TaskTemplate.Resources.Reservations.NanoCPUs}} limit_cpu={{.Spec.TaskTemplate.Resources.Limits.NanoCPUs}}'

echo "== 失败一：约束无解 =="
docker service create -d --name "$P-nomatch" --replicas 2 \
  --constraint 'node.hostname==no-such-node' busybox:1.36 sleep 3600 >/dev/null 2>&1 || true
sleep 1
docker service ps --filter 'desired-state=running' "$P-nomatch" --format '{{.CurrentState}}' | awk '{print $1}' | sort | uniq -c | awk '{print $2"="$1}'
docker service ps --no-trunc "$P-nomatch" --format '{{.Error}}' | sort -u

echo "== 失败二：唯一节点被排空 =="
N=$(docker node ls -q | head -1)
docker node update --availability drain "$N" >/dev/null
docker service create -d --name "$P-drain" --replicas 2 busybox:1.36 sleep 3600 >/dev/null 2>&1 || true
sleep 1
docker service ps --filter 'desired-state=running' "$P-drain" --format '{{.CurrentState}}' | awk '{print $1}' | sort | uniq -c | awk '{print $2"="$1}'
docker service ps --no-trunc "$P-drain" --format '{{.Error}}' | sort -u

echo "== 恢复节点 =="
docker node update --availability active "$N" >/dev/null
sleep 2
docker service ps --filter 'desired-state=running' "$P-drain" --format '{{.CurrentState}}' | awk '{print $1}' | sort | uniq -c | awk '{print $2"="$1}'

echo "== 可退：删除本次服务 =="
docker service rm "$P-ok" "$P-nomatch" "$P-drain" >/dev/null
if [ "$created_swarm" = 1 ]; then docker swarm leave --force >/dev/null 2>&1 || true; fi
docker info --format 'AFTER={{.Swarm.LocalNodeState}}'

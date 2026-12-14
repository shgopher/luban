#!/usr/bin/env bash
# 18.5 生产版：Redis 7.4.1 + Sentinel（3 哨兵、quorum 2）演示检测 / 决策 / 提升 / fence / 改路由
# 只创建容器与网络；停掉的容器保留，不执行 docker rm / network rm。
# 客户端命令从仍存活的容器内部按固定容器 IP 发出，macOS Docker Desktop 与 Linux 都能复现。
set -u

NET=luban185e-net
SUBNET=172.37.18.0/24
IMAGE=redis:7.4.1
M=luban185e-master
R=luban185e-replica
S1=luban185e-sentinel-1
S2=luban185e-sentinel-2
S3=luban185e-sentinel-3

say() { echo; echo "===== $* ====="; }
get_ip() { docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$1" 2>/dev/null; }
client_host() {
  for c in "${R}" "${S1}" "${S2}" "${S3}" "${M}"; do
    [ "$(docker inspect -f '{{.State.Running}}' "$c" 2>/dev/null)" = true ] && { echo "$c"; return; }
  done
  echo "${R}"
}
cli() { local ip=$1 port=$2; shift 2; docker exec "$(client_host)" redis-cli -h "$ip" -p "$port" "$@" 2>&1; }
wait_for() { local ip=$1 port=$2 want=$3; shift 3
  for i in $(seq 1 40); do
    out=$(cli "$ip" "$port" "$@" | head -1)
    [ "$out" = "$want" ] && { echo "$out"; return 0; }
    sleep 1
  done
  echo "TIMEOUT: $ip:$port $* (last=$out)"; return 1
}
master_addr() { cli "${SIP1}" 26379 SENTINEL get-master-addr-by-name m185 | head -1; }
role_of() { cli "$1" 6379 INFO replication | tr -d '\r' | grep '^role:' | cut -d: -f2; }

say '0) 版本与环境'
docker version --format 'Docker {{.Server.Version}}'
docker run --rm "${IMAGE}" redis-server --version

say '1) 建网络与一主一从（只新建，不删除已有资源）'
docker network inspect "${NET}" >/dev/null 2>&1 || docker network create --subnet "${SUBNET}" "${NET}" >/dev/null
docker inspect "${M}" >/dev/null 2>&1 || docker run -d --name "${M}" --network "${NET}" "${IMAGE}" redis-server --appendonly yes --loglevel warning >/dev/null
docker inspect "${R}" >/dev/null 2>&1 || docker run -d --name "${R}" --network "${NET}" "${IMAGE}" redis-server --replicaof "${M}" 6379 --appendonly yes --loglevel warning >/dev/null
docker start "${M}" >/dev/null 2>&1 || true
docker start "${R}" >/dev/null 2>&1 || true
wait_for "${M}" 6379 PONG PING
wait_for "${R}" 6379 PONG PING
MIP=$(get_ip "${M}"); RIP=$(get_ip "${R}"); SIP1=$(get_ip "${S1}")
if [ "$(role_of "${MIP}")" != master ]; then echo "复位主库 → $(cli "${MIP}" 6379 SLAVEOF NO ONE)"; fi
if [ "$(role_of "${RIP}")" != slave ]; then echo "重建复制关系 → $(cli "${RIP}" 6379 REPLICAOF "${MIP}" 6379)"; fi
for i in $(seq 1 20); do
  st=$(cli "${RIP}" 6379 INFO replication | tr -d '\r' | grep '^master_link_status:' | cut -d: -f2)
  [ "${st}" = up ] && break; sleep 1
done
echo "主 / 从容器地址：${MIP} / ${RIP}（复制链路 ${st}）"
echo "复制状态：$(cli "${RIP}" 6379 INFO replication | tr -d '\r' | grep -E '^(role|master_host|master_link_status|slave_read_repl_offset|master_repl_offset):' | tr '\n' ' ')"
echo "写+读：$(cli "${MIP}" 6379 SET failover:ver v0) / $(cli "${RIP}" 6379 GET failover:ver)"

say '2) 启动三个 Sentinel：down-after-milliseconds=1000，quorum=2'
for s in "${S1}" "${S2}" "${S3}"; do
  docker inspect "$s" >/dev/null 2>&1 || docker run -d --name "$s" --network "${NET}" "${IMAGE}" sleep infinity >/dev/null
  docker start "$s" >/dev/null 2>&1 || true
  ip=$(get_ip "$s")
  docker exec "$s" sh -c "printf '%s\n' \
    'port 26379' \
    'sentinel monitor m185 ${MIP} 6379 2' \
    'sentinel down-after-milliseconds m185 1000' \
    'sentinel failover-timeout m185 10000' \
    'sentinel parallel-syncs m185 1' > /tmp/sentinel.conf"
  docker exec -d "$s" redis-sentinel /tmp/sentinel.conf
done
SIP1=$(get_ip "${S1}")
for s in "${S1}" "${S2}" "${S3}"; do
  ip=$(get_ip "$s")
  wait_for "$ip" 26379 PONG PING >/dev/null
  echo "重置 $s → $(cli "$ip" 26379 SENTINEL RESET m185)"
done
wait_for "${SIP1}" 26379 "${MIP}" SENTINEL get-master-addr-by-name m185
for i in $(seq 1 20); do
  slaves=$(cli "${SIP1}" 26379 SENTINEL slaves m185)
  [ -n "$slaves" ] && break
  sleep 1
done
echo "哨兵已发现备库：$(echo "$slaves" | head -2 | tr '\n' ' ')"

say '3) 失败路径 A：客户端路由指错，写到备库会被拒绝'
echo -n '直接写备库 → '
cli "${RIP}" 6379 SET wrong:route 1
echo -n '经哨兵发现主地址 → '
master_addr
cli "${MIP}" 6379 SET failover:ver v1 >/dev/null
sleep 1
echo "写+读：v1 / $(cli "${RIP}" 6379 GET failover:ver)"

say '4) 检测：主库停机，约 1s 后被标记主观/客观下线'
echo "停机前 GET：$(cli "${MIP}" 6379 GET failover:ver)"
docker stop "${M}" >/dev/null
echo -n '旧主连接拒绝 → '
cli "${MIP}" 6379 PING
sleep 2
docker logs "${S1}" 2>&1 | grep -E '\+sdown|\+odown|vote' | tail -6

say '5) 决策 + 提升：哨兵选出新主，客户端换地址读到同一份数据'
for i in $(seq 1 30); do newmaster=$(master_addr); [ "${newmaster}" = "${RIP}" ] && break; sleep 1; done
echo "SENTINEL get-master-addr-by-name m185 → ${newmaster}:6379"
echo "新主复制状态：$(cli "${RIP}" 6379 INFO replication | tr -d '\r' | grep -E '^(role|master_host|master_port):' | tr '\n' ' ')"
echo "新主 GET：$(cli "${RIP}" 6379 GET failover:ver)"
echo -n '旧连接 GET → '
cli "${MIP}" 6379 GET failover:ver

say '6) fence：旧主重启后已被降级为从库，写不进去'
docker start "${M}" >/dev/null
for i in $(seq 1 30); do role=$(role_of "${MIP}"); [ "${role}" = slave ] && break; sleep 1; done
echo "旧主复制状态：role=${role} $(cli "${MIP}" 6379 INFO replication | tr -d '\r' | grep '^master_host:' | tr '\n' ' ')"
echo -n '旧主 SET → '
cli "${MIP}" 6379 SET fence:test 1

say '7) 改路由：客户端按哨兵返回的地址重连'
echo "路由指向：$(cli "${SIP1}" 26379 SENTINEL get-master-addr-by-name m185 | tr '\n' ' ')"
echo "业务读写：$(cli "${RIP}" 6379 SET order:42 PAID) / $(cli "${RIP}" 6379 GET order:42)"

say '8) 可退：手动切回原主，恢复写入'
cli "${SIP1}" 26379 SENTINEL failover m185
for i in $(seq 1 30); do back=$(master_addr); [ "${back}" = "${MIP}" ] && break; sleep 1; done
echo "回切后主地址：${back}"
for i in $(seq 1 30); do role=$(role_of "${MIP}"); [ "${role}" = master ] && break; sleep 1; done
echo "原主角色：${role}"
echo "回切后可写：$(cli "${MIP}" 6379 SET rollback:ok 1) / $(cli "${MIP}" 6379 GET rollback:ok)"

say '9) 收尾状态（容器保留，未删除）'
docker ps --filter "name=luban185e-" --format '{{.Names}} {{.Status}}'

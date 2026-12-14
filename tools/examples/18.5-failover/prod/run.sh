#!/usr/bin/env bash
# 18.5 生产版：Redis 7.4.1 + Sentinel（3 哨兵、quorum 2）演示检测 / 决策 / 提升 / fence / 改路由
# 只创建容器与网络；停掉的容器保留，不执行 docker rm / network rm。
set -u

NET=luban185-net
SUBNET=172.28.18.0/24
IMAGE=redis:7.4.1
M=172.28.18.10
R=172.28.18.11
S1=172.28.18.21
S2=172.28.18.22
S3=172.28.18.23
CM=luban185-master
CR=luban185-replica
CS1=luban185-sentinel-1
CS2=luban185-sentinel-2
CS3=luban185-sentinel-3

say() { echo; echo "===== $* ====="; }
rcli() { redis-cli -h "$1" -p "${2:-6379}" "${@:3}" --raw 2>&1; }
wait_for() { # $1 ip  $2 port  $3 cmd...
  local ip=$1 port=$2; shift 2
  for i in $(seq 1 40); do
    out=$(redis-cli -h "$ip" -p "$port" "$@" --raw 2>/dev/null | head -1 || true)
    case "$out" in PONG|master|slave|"$M"|"$R"|OK) echo "$out"; return 0;; esac
    sleep 1
  done
  echo "TIMEOUT: $ip:$port $* (last=$out)"; return 1
}

say '0) 版本与环境'
docker version --format 'Docker {{.Server.Version}}'
docker run --rm "$IMAGE" redis-server --version

say '1) 建网络与一主一从（只新建，不删除已有资源）'
docker network inspect "$NET" >/dev/null 2>&1 || docker network create --subnet "$SUBNET" "$NET"
for pair in "$CM:$M" "$CR:$R"; do
  name=${pair%%:*}; ip=${pair##*:}
  docker inspect "$name" >/dev/null 2>&1 || \
    docker run -d --name "$name" --network "$NET" --ip "$ip" "$IMAGE" \
      redis-server --appendonly yes --loglevel warning >/dev/null
  docker start "$name" >/dev/null 2>&1 || true
done
wait_for "$M" 6379 PING
wait_for "$R" 6379 PING
redis-cli -h "$R" INFO replication | grep -E '^(role|master_host|master_link_status):'
redis-cli -h "$M" SET failover:ver v0
redis-cli -h "$R" GET failover:ver

say '2) 启动三个 Sentinel：down-after-milliseconds=1000，quorum=2'
for pair in "$CS1:$S1" "$CS2:$S2" "$CS3:$S3"; do
  name=${pair%%:*}; ip=${pair##*:}
  docker inspect "$name" >/dev/null 2>&1 || docker run -d --name "$name" --network "$NET" --ip "$ip" "$IMAGE" sleep infinity >/dev/null
  docker start "$name" >/dev/null 2>&1 || true
  docker exec "$name" sh -c "printf '%s\n' \
    'port 26379' \
    'sentinel announce-ip $ip' \
    'sentinel announce-port 26379' \
    'sentinel monitor m185 $M 6379 2' \
    'sentinel down-after-milliseconds m185 1000' \
    'sentinel failover-timeout m185 10000' \
    'sentinel parallel-syncs m185 1' > /tmp/sentinel.conf"
  docker exec -d "$name" redis-sentinel /tmp/sentinel.conf
done
for ip in "$S1" "$S2" "$S3"; do wait_for "$ip" 26379 PING >/dev/null; done
wait_for "$S1" 26379 SENTINEL get-master-addr-by-name m185

say '3) 失败路径 A：quorum 不足时，手动切换被拒绝'
docker stop "$CS2" "$CS3" >/dev/null
docker stop "$CM" >/dev/null
sleep 2
echo "S1 看到的旧主地址：$(redis-cli -h "$S1" -p 26379 SENTINEL get-master-addr-by-name m185 | tr '\n' ' ')"
echo -n 'SENTINEL failover m185 → '
redis-cli -h "$S1" -p 26379 SENTINEL failover m185 2>&1
sleep 1
docker start "$CM" >/dev/null
docker start "$CS2" "$CS3" >/dev/null
for i in $(seq 1 30); do
  a=$(redis-cli -h "$S1" -p 26379 SENTINEL get-master-addr-by-name m185 | head -1)
  [ "$a" = "$M" ] && break
  sleep 1
done
echo "恢复后主地址：$a"
redis-cli -h "$M" SET failover:ver v1
redis-cli -h "$R" GET failover:ver

say '4) 检测：主库停机，约 1s 后被标记主观/客观下线'
echo "停机前 GET：$(redis-cli -h "$M" GET failover:ver)"
docker stop "$CM" >/dev/null
echo -n '旧主连接拒绝 → '
redis-cli -h "$M" PING 2>&1
sleep 2
docker logs "$CS1" 2>&1 | grep -E '\+sdown|\+odown|vote' | tail -6

say '5) 决策 + 提升：哨兵选出新主，客户端换地址读到同一份数据'
for i in $(seq 1 30); do
  newmaster=$(redis-cli -h "$S1" -p 26379 SENTINEL get-master-addr-by-name m185 | head -1)
  [ "$newmaster" = "$R" ] && break
  sleep 1
done
echo "SENTINEL get-master-addr-by-name m185 → $newmaster:6379"
redis-cli -h "$R" INFO replication | grep -E '^(role|master_host|master_port):'
echo "新主 GET：$(redis-cli -h "$R" GET failover:ver)"
echo "旧连接 GET：$(redis-cli -h "$M" GET failover:ver 2>&1)"

say '6) fence：旧主重启后已被降级为从库，写不进去'
docker start "$CM" >/dev/null
for i in $(seq 1 30); do
  role=$(redis-cli -h "$M" INFO replication | tr -d '\r' | grep '^role:' | cut -d: -f2)
  [ "$role" = "slave" ] && break
  sleep 1
done
echo "旧主 INFO replication：role=$role $(redis-cli -h "$M" INFO replication | tr -d '\r' | grep '^master_host:' | tr '\n' ' ')"
echo -n '旧主 SET → '
redis-cli -h "$M" SET fence:test 1 2>&1

say '7) 改路由：客户端按哨兵返回的地址重连'
addr=$(redis-cli -h "$S1" -p 26379 SENTINEL get-master-addr-by-name m185 | tr '\n' ' ')
echo "路由指向：$addr"
echo "业务读写：$(redis-cli -h "$R" SET order:42 PAID) / $(redis-cli -h "$R" GET order:42)"

say '8) 失败路径 B + 可退：手动切回原主，恢复写入'
redis-cli -h "$S1" -p 26379 SENTINEL failover m185
for i in $(seq 1 30); do
  back=$(redis-cli -h "$S1" -p 26379 SENTINEL get-master-addr-by-name m185 | head -1)
  [ "$back" = "$M" ] && break
  sleep 1
done
echo "回切后主地址：$back"
for i in $(seq 1 30); do
  role=$(redis-cli -h "$M" INFO replication | tr -d '\r' | grep '^role:' | cut -d: -f2)
  [ "$role" = "master" ] && break
  sleep 1
done
echo "原主角色：$role"
echo "回切后可写：$(redis-cli -h "$M" SET rollback:ok 1) / $(redis-cli -h "$M" GET rollback:ok)"

say '9) 收尾状态（容器保留，未删除）'
docker ps --filter "name=luban185-" --format '{{.Names}} {{.Status}}'

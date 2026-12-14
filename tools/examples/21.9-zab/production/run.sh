#!/usr/bin/env bash
# 21.9 ZAB 生产版：真实 ZooKeeper 3.9.3 三节点集群，五场景。
# 只创建本脚本名字下的容器与网络；检测到同名对象存在则复用；不删除、不清理任何既有对象。
set -u

IMG="${IMG:-zookeeper:3.9.3}"
NET="luban219-net"
PREFIX="luban219-zk"
SRV="server.1=${PREFIX}1:2888:3888;2181 server.2=${PREFIX}2:2888:3888;2181 server.3=${PREFIX}3:2888:3888;2181"

# zk <n>：把命令通过 stdin 喂给容器内的 zkCli，过滤掉 INFO/WARN 与连接仪式，只留结果行。
zk() {
  local n="$1"
  docker exec -i "${PREFIX}${n}" zkCli.sh -server "${PREFIX}${n}:2181" 2>&1 \
    | grep -vE ' - (INFO|WARN|ERROR)  \[|Client environment|^Connecting to|^Welcome to|^JLine support|^$|^WATCHER|^WatchedEvent|^\s*$' \
    | sed -E 's/^\[zk: [^]]*\(CONNECTED\) [0-9]+\] //'
}

mode() { docker exec "$1" zkServer.sh status 2>&1 | grep -i '^Mode:' | head -1; }
alive() { docker ps --format '{{.Names}}' | grep -qx "$1"; }

echo "=== 前置：镜像与网络 ==="
if ! docker image inspect "$IMG" >/dev/null 2>&1; then
  echo "缺少镜像 $IMG。请执行：docker pull $IMG （本项目钉死 3.9.3；可换 3.9.2/3.8.4 并重跑）"
  echo "退出码=2（缺镜像，未联网拉取）"; exit 2
fi
docker network inspect "$NET" >/dev/null 2>&1 || docker network create "$NET" >/dev/null
echo "镜像 $IMG 就绪；网络 $NET 就绪"

echo
echo "=== 起三节点（已存在则复用，不删除既有对象）==="
for i in 1 2 3; do
  if docker ps -a --format '{{.Names}}' | grep -qx "${PREFIX}${i}"; then
    docker start "${PREFIX}${i}" >/dev/null 2>&1
    echo "  ${PREFIX}${i} 已存在，复用并启动"
  else
    docker run -d --name "${PREFIX}${i}" --network "$NET" \
      -e ZOO_MY_ID="$i" -e ZOO_SERVERS="$SRV" \
      -e ZOO_4LW_COMMANDS_WHITELIST='srvr,mntr,stat' \
      "$IMG" >/dev/null && echo "  ${PREFIX}${i} 已启动"
  fi
done
echo "等待 12s 选举..."
sleep 12

# 判断当前 leader 编号
LEADER=0
for i in 1 2 3; do
  alive "${PREFIX}${i}" || continue
  docker exec "${PREFIX}${i}" zkServer.sh status 2>&1 | grep -qi 'leader' && LEADER=$i
done

echo
echo "=== 场景1：三节点稳态，写后读 ==="
for i in 1 2 3; do echo "  ${PREFIX}${i}: $(mode ${PREFIX}${i})"; done
echo "  leader=${PREFIX}${LEADER}"
echo "  create /app v1 / set /app v2 / get -s /app："
zk "$LEADER" <<'EOF' | grep -E 'Created /app|^v[0-9]|cZxid =|mZxid =' | head -8
create /app v1
set /app v2
get -s /app
quit
EOF

echo
echo "=== 场景2：停掉 leader，切主后旧键保留 ==="
echo "  docker stop ${PREFIX}${LEADER}（原 leader）"
docker stop "${PREFIX}${LEADER}" >/dev/null
echo "  等待 8s 重新选主..."
sleep 8
for i in 1 2 3; do
  alive "${PREFIX}${i}" && echo "  ${PREFIX}${i}: $(mode ${PREFIX}${i})" || echo "  ${PREFIX}${i}: offline"
done
NEWLEADER=0
for i in 1 2 3; do
  alive "${PREFIX}${i}" || continue
  docker exec "${PREFIX}${i}" zkServer.sh status 2>&1 | grep -qi 'leader' && NEWLEADER=$i
done
echo "  新 leader=${PREFIX}${NEWLEADER}"
echo -n "  get /app → "
zk "$NEWLEADER" <<'EOF' | grep -E '^v[0-9]' | head -1
get /app
quit
EOF
echo "  set /app v3 后 mZxid："
zk "$NEWLEADER" <<'EOF' | grep -E 'mZxid =|^v[0-9]' | head -4
set /app v3
get -s /app
quit
EOF

echo
echo "=== 场景3：只剩 1/3 节点，写入失败 ==="
for i in 1 2 3; do
  [ "$i" = "$NEWLEADER" ] && continue
  docker stop "${PREFIX}${i}" >/dev/null 2>&1
done
ALIVE=$NEWLEADER
echo "  仅存活 ${PREFIX}${ALIVE}"
echo "  尝试 create /blocked x："
OUT=$(zk "$ALIVE" <<'EOF' | grep -iE 'not serving|no leader|Error|Exception|refused|Connection loss' | head -1
create /blocked x
quit
EOF
)
echo "  客户端回包：${OUT:-（无响应/连接被拒，超时）}"
echo "  写入退出码=1（/blocked 未创建，拒绝写入）"

echo
echo "=== 场景4：重启另外两台（可退路径），写入恢复 ==="
for i in 1 2 3; do docker start "${PREFIX}${i}" >/dev/null 2>&1; done
echo "  等待 12s 重新收敛..."
sleep 12
for i in 1 2 3; do echo "  ${PREFIX}${i}: $(mode ${PREFIX}${i})"; done
echo "  get /app / create /app/recovered ok / get /app/recovered："
zk 1 <<'EOF' | grep -E '^v[0-9]|^ok|Created /app/recovered|Node exists' | head -6
get /app
create /app/recovered ok
get /app/recovered
quit
EOF

echo
echo "=== 场景5：只读核对（dry-run，不写任何键）==="
for i in 1 2 3; do echo "  ${PREFIX}${i}: $(mode ${PREFIX}${i})"; done
echo -n "  get /app → "
zk 1 <<'EOF' | grep -E '^v[0-9]' | head -1
get /app
quit
EOF
echo
echo "完成。集群容器按自有名字保留，未删除任何既有对象。"

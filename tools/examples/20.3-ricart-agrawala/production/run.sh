#!/bin/bash
# 20.3 生产版：用真 etcd 3.5.16 演示「全票互斥」的性质。
# 5 个票键模拟 5 个参与裁决的节点；客户端要进入临界区，须用一次 txn
# 确认全部票键为空并原子占位——对应 RA「拿满所有人的回复才进入」。
# 只在自有命名空间 /luban203/ 下建键，复用容器，不删除任何既有对象。
set -u

IMG=quay.io/coreos/etcd:v3.5.16
C=luban203-etcd
B=/luban203/$(date +%s)
K1=${B}/vote/node1; K2=${B}/vote/node2; K3=${B}/vote/node3
K4=${B}/vote/node4; K5=${B}/vote/node5
# etcd 镜像无 sh：命令在宿主机侧分词，docker exec -i 传 stdin（txn 需要）
ctl() { docker exec -i "${C}" etcdctl $*; }

echo "=== 前置：镜像 / 容器 ==="
if ! docker image inspect "${IMG}" >/dev/null 2>&1; then
  echo "缺镜像 ${IMG}；请 docker pull ${IMG}（可换 3.5.15 / 3.5.17 后重跑）"
  echo "退出码=2（未联网拉取）"; exit 2
fi
if ! docker ps -a --format '{{.Names}}' | grep -qx "${C}"; then
  docker run -d --name "${C}" "${IMG}" /usr/local/bin/etcd \
    --name luban203 --data-dir /etcd-data \
    --listen-client-urls http://0.0.0.0:2379 --advertise-client-urls http://127.0.0.1:2379 \
    --listen-peer-urls http://0.0.0.0:2380 --initial-advertise-peer-urls http://127.0.0.1:2380 \
    --initial-cluster luban203=http://127.0.0.1:2380 >/dev/null
  echo "容器 ${C} 已创建"
else
  docker start "${C}" >/dev/null 2>&1
  echo "容器 ${C} 已存在，复用并启动"
fi
for i in 1 2 3 4 5 6 7 8 9 10; do
  ctl endpoint health >/dev/null 2>&1 && break
  sleep 1
done
ctl version | head -2
echo "命名空间=${B}"
echo

echo "=== 准备：短租约占位后自然到期，让 5 个票键回到空（不删任何对象）==="
PRE=$(ctl lease grant 1 | awk '{print $2}')
for K in "${K1}" "${K2}" "${K3}" "${K4}" "${K5}"; do ctl put "${K}" INIT --lease="${PRE}" >/dev/null; done
for i in 1 2 3 4 5 6 7 8; do
  [ -z "$(ctl get "${K1}" --print-value-only)" ] && break
  sleep 1
done
V1=$(ctl get "${K1}" --print-value-only); [ -z "${V1}" ] && V1="<empty>"
echo "票键1当前值=${V1}"
echo

echo "=== 场景1：全票进入——5 票键全空，一次 txn 全占位 -> SUCCESS ==="
L1=$(ctl lease grant 20 | awk '{print $2}')
CMP_ALL=$(printf 'mod("%s") = "0"\nmod("%s") = "0"\nmod("%s") = "0"\nmod("%s") = "0"\nmod("%s") = "0"\n' "${K1}" "${K2}" "${K3}" "${K4}" "${K5}")
PUT_ALL=$(printf 'put %s A --lease=%s\nput %s A --lease=%s\nput %s A --lease=%s\nput %s A --lease=%s\nput %s A --lease=%s\n' "${K1}" "${L1}" "${K2}" "${L1}" "${K3}" "${L1}" "${K4}" "${L1}" "${K5}" "${L1}")
printf '%s\n\n%s\n\nget %s\n\n' "${CMP_ALL}" "${PUT_ALL}" "${K1}" | ctl txn > /tmp/luban203-txn-all.txt 2>&1
R_ALL=$(head -1 /tmp/luban203-txn-all.txt)
echo "全票 txn 结果=${R_ALL}"
echo "占位后票键1值=$(ctl get "${K1}" --print-value-only) 票键5值=$(ctl get "${K5}" --print-value-only)"
echo "进入临界区=$([ "${R_ALL}" = SUCCESS ] && echo true || echo false)"
echo

echo "=== 场景2：一个节点不可达（票键3被占）-> 全票 txn FAILURE（零容错）==="
LB=$(ctl lease grant 20 | awk '{print $2}')
ctl put "${K3}" BLOCKED --lease="${LB}" >/dev/null
LF=$(ctl lease grant 1 | awk '{print $2}')
for K in "${K1}" "${K2}" "${K4}" "${K5}"; do ctl put "${K}" S --lease="${LF}" >/dev/null; done
for i in 1 2 3 4 5 6 7 8; do
  [ -z "$(ctl get "${K1}" --print-value-only)" ] && break
  sleep 1
done
printf '%s\n\n%s\n\nget %s\n\n' "${CMP_ALL}" "${PUT_ALL}" "${K1}" | ctl txn > /tmp/luban203-txn-block.txt 2>&1
R_BLOCK=$(head -1 /tmp/luban203-txn-block.txt)
echo "票键3值=$(ctl get "${K3}" --print-value-only)"
echo "全票 txn 结果=${R_BLOCK}"
echo "任一节点不可达即进不去=$([ "${R_BLOCK}" = FAILURE ] && echo true || echo false)"
echo

echo "=== 场景3：多数派降级——只要求 3/5 票键为空，容忍 2 个被占 ==="
LQ=$(ctl lease grant 20 | awk '{print $2}')
ctl put "${K4}" BLOCKED --lease="${LB}" >/dev/null
CMP_Q=$(printf 'mod("%s") = "0"\nmod("%s") = "0"\nmod("%s") = "0"\n' "${K1}" "${K2}" "${K5}")
PUT_Q=$(printf 'put %s Q --lease=%s\nput %s Q --lease=%s\nput %s Q --lease=%s\n' "${K1}" "${LQ}" "${K2}" "${LQ}" "${K5}" "${LQ}")
printf '%s\n\n%s\n\nget %s\n\n' "${CMP_Q}" "${PUT_Q}" "${K1}" | ctl txn > /tmp/luban203-txn-q.txt 2>&1
R_Q=$(head -1 /tmp/luban203-txn-q.txt)
printf '%s\n\n%s\n\nget %s\n\n' "${CMP_ALL}" "${PUT_ALL}" "${K1}" | ctl txn > /tmp/luban203-txn-all2.txt 2>&1
R_ALL2=$(head -1 /tmp/luban203-txn-all2.txt)
echo "被占票键数=2（node3,node4）"
echo "多数派(3/5) txn 结果=${R_Q}"
echo "全票(5/5) txn 结果=${R_ALL2}"
echo "多数派容忍少数故障=$([ "${R_Q}" = SUCCESS ] && [ "${R_ALL2}" = FAILURE ] && echo true || echo false)"
echo

echo "=== 场景4：租约到期自动放票（对应节点恢复 / 持锁者崩溃）==="
echo "到期前票键1值=$(ctl get "${K1}" --print-value-only)"
echo "到期前租约=$(ctl lease timetolive "${LQ}" 2>&1 | head -1)"
sleep 21
echo "到期后租约=$(ctl lease timetolive "${LQ}" 2>&1 | head -1)"
V2=$(ctl get "${K1}" --print-value-only); [ -z "${V2}" ] && V2="<empty>"
echo "到期后票键1值=${V2}"
echo

echo "=== 失败路径（真实报错与退出码）==="
set +e
docker exec "${C}" etcdctl --endpoints=http://127.0.0.1:23999 get "${K1}" > /tmp/luban203-e1.txt 2>&1
E1=$?
echo "错误端点：rc=${E1} $(grep -o 'connection refused' /tmp/luban203-e1.txt | head -1)"
docker exec "${C}" etcdctl put "${K1}" X --lease=deadbeefdeadbeef > /tmp/luban203-e2.txt 2>&1
E2=$?
echo "非法租约ID：rc=${E2} $(grep -o 'bad lease ID.*expecting ID in Hex' /tmp/luban203-e2.txt | head -1)"
echo "全票被拒：txn结果=${R_BLOCK}（任一票键被占时必须 FAILURE）"
echo

echo "=== 可退：只读核对，不写不删 ==="
ctl endpoint health | tail -1
echo "只读复核票键3值=$(ctl get "${K3}" --print-value-only)"
echo "退出码=0（只读核对完成，未删除任何键/容器）"

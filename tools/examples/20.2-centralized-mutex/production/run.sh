#!/usr/bin/env bash
# 20.2 生产版：真实 etcd 3.5.16 上的集中式互斥（租约 + fencing token）。
# 只创建本脚本自有的容器与键；同名容器复用；不删除任何既有对象。
set -u

IMG="${IMG:-quay.io/coreos/etcd:v3.5.16}"
C="luban202-etcd"
# 每次运行用新键名，避免上一轮 fencing 留下的无租约值挡住 create=0；
# 只新建自有键，不删除、不覆盖任何既有对象。
RUN_ID="${RUN_ID:-$(date +%s)}"
KEY="/luban202/lock-${RUN_ID}"
echo "本轮键=${KEY}"

ctl() { docker exec -i "${C}" etcdctl "$@"; }
rev() { ctl get "${KEY}" -w=json | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d["kvs"][0]["mod_revision"] if d.get("kvs") else "0")'; }
truth() { if [ "$1" = "true" ]; then echo true; else echo false; fi; }

echo "=== 前置：镜像 / 容器 / 版本 ==="
if ! docker image inspect "${IMG}" >/dev/null 2>&1; then
  echo "缺少镜像 ${IMG}；请执行 docker pull ${IMG}（可换钉死版本 3.5.15 / 3.5.17 后重跑）"
  echo "退出码=2（缺镜像，未联网拉取）"; exit 2
fi
if ! docker ps -a --format '{{.Names}}' | grep -qx "${C}"; then
  docker run -d --name "${C}" "${IMG}" /usr/local/bin/etcd \
    --name luban202 --data-dir /etcd-data \
    --listen-client-urls http://0.0.0.0:2379 --advertise-client-urls http://127.0.0.1:2379 \
    --listen-peer-urls http://0.0.0.0:2380 --initial-advertise-peer-urls http://127.0.0.1:2380 \
    --initial-cluster luban202=http://127.0.0.1:2380 >/dev/null
  echo "容器 ${C} 已创建"
else
  docker start "${C}" >/dev/null 2>&1
  echo "容器 ${C} 已存在，复用并启动"
fi
for _ in 1 2 3 4 5 6 7 8 9 10; do
  ctl endpoint health >/dev/null 2>&1 && break
  sleep 1
done
ctl version | head -2
ctl endpoint health
echo

echo "=== 场景1：协调者用一次 txn 原子授权，token = key 的 mod_revision ==="
G1=$(ctl lease grant 5)
L1=$(echo "${G1}" | awk '{print $2}')
echo "${G1}"
printf 'create("%s") = "0"\n\nput %s A --lease=%s\n\nget %s\n\n' "${KEY}" "${KEY}" "${L1}" "${KEY}" | ctl txn | head -4
R1=$(rev)
echo "TOKEN_1=${R1} 当前值=$(ctl get "${KEY}" --print-value-only) 租约=$(ctl lease timetolive "${L1}" | head -1)"
echo

echo "=== 场景2：续租期间可读；持有者停顿超过 TTL 后锁自动释放 ==="
timeout 3 ctl lease keep-alive "${L1}" >/dev/null 2>&1 &
KP=$!
sleep 1
if ctl lease timetolive "${L1}" >/dev/null 2>&1; then echo "LEASE_ALIVE=true"; else echo "LEASE_ALIVE=false"; fi
wait "${KP}" 2>/dev/null
sleep 6
echo "过期后租约查询：$(ctl lease timetolive "${L1}" 2>&1 | head -1)"
HOLDER=$(ctl get "${KEY}" --print-value-only)
echo "过期后 KEY_PRESENT=$(truth "$([ -n "${HOLDER}" ] && echo true || echo false)")"
echo

echo "=== 场景3：新持有者拿到更大的 token ==="
G2=$(ctl lease grant 5)
L2=$(echo "${G2}" | awk '{print $2}')
echo "${G2}"
printf 'create("%s") = "0"\n\nput %s B --lease=%s\n\nget %s\n\n' "${KEY}" "${KEY}" "${L2}" "${KEY}" | ctl txn | head -4
R2=$(rev)
echo "TOKEN_2=${R2} TOKEN_ADVANCED=$(truth "$([ "${R2}" -gt "${R1}" ] && echo true || echo false)")"
echo

echo "=== 场景4：fencing——存储侧比较 token，旧持有者写被拒 ==="
printf 'mod("%s") = "%s"\n\nput %s STALE\n\nget %s\n\n' "${KEY}" "${R1}" "${KEY}" "${KEY}" | ctl txn > /tmp/luban202-old.txt 2>&1
OLD=$(head -1 /tmp/luban202-old.txt)
printf 'mod("%s") = "%s"\n\nput %s FRESH\n\nget %s\n\n' "${KEY}" "${R2}" "${KEY}" "${KEY}" | ctl txn > /tmp/luban202-new.txt 2>&1
NEW=$(head -1 /tmp/luban202-new.txt)
echo "旧 token=${R1} 结果=${OLD}"
echo "新 token=${R2} 结果=${NEW}"
echo "OLD_FENCED=$(truth "$([ "${OLD}" = FAILURE ] && echo true || echo false)") NEW_ACCEPTED=$(truth "$([ "${NEW}" = SUCCESS ] && echo true || echo false)")"
echo "最终值=$(ctl get "${KEY}" --print-value-only)"
echo

echo "=== 场景5：真实失败路径（错误文本 + 退出码）==="
set +e
ctl --endpoints=http://127.0.0.1:23999 get "${KEY}" >/tmp/luban202-e1.txt 2>&1
E1=$?
echo "错误端点：rc=${E1} $(grep -o 'connection refused' /tmp/luban202-e1.txt | head -1)"
ctl put "${KEY}" C --lease="${L1}" >/tmp/luban202-e2.txt 2>&1
E2=$?
echo "已过期租约写入：rc=${E2} $(head -1 /tmp/luban202-e2.txt)"
printf 'mod("%s") ???\n\n' "${KEY}" | ctl txn >/tmp/luban202-e3.txt 2>&1
E3=$?
echo "非法 txn 语法：rc=${E3} $(head -1 /tmp/luban202-e3.txt)"
printf 'create("%s") = "0"\n\nput %s D --lease=%s\n\nget %s\n\n' "${KEY}" "${KEY}" "${L2}" "${KEY}" | ctl txn >/tmp/luban202-e4.txt 2>&1
E4=$?
echo "已有持有者时重复授权：rc=${E4} $(head -1 /tmp/luban202-e4.txt)"
echo

echo "=== 可退：只读核对，不写不删 ==="
ctl endpoint health
echo "只读复核 最终值=$(ctl get "${KEY}" --print-value-only)"
echo "退出码=0（只读核对完成）"

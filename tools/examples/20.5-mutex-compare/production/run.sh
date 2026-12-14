#!/usr/bin/env bash
# 20.5 生产版：真 etcd 3.5.16 上验证集中式互斥的租约、竞争、过期与 fencing。
# 只创建本脚本自有名字的容器和键；同名容器复用；不删除任何既有对象。
set -u

IMG="${IMG:-quay.io/coreos/etcd:v3.5.16}"
C="luban205-etcd"
KEY="/luban205/lock"

ctl() { docker exec -i "$C" etcdctl "$@"; }
rev() { ctl get "$KEY" -w=json | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d["kvs"][0]["mod_revision"] if d.get("kvs") else "0")'; }
boolean() { if [ "$1" = "true" ]; then echo true; else echo false; fi; }

echo "=== 前置：镜像、容器、版本 ==="
if ! docker image inspect "$IMG" >/dev/null 2>&1; then
  echo "缺少镜像 $IMG。请执行 docker pull $IMG（可换钉死版本 3.5.15 / 3.5.17 后重跑）"
  echo "退出码=2（缺镜像，未联网拉取）"
  exit 2
fi
if ! docker ps -a --format '{{.Names}}' | grep -qx "$C"; then
  docker run -d --name "$C" "$IMG" /usr/local/bin/etcd \
    --name luban205 --data-dir /etcd-data \
    --listen-client-urls http://0.0.0.0:2379 --advertise-client-urls http://127.0.0.1:2379 \
    --listen-peer-urls http://0.0.0.0:2380 --initial-advertise-peer-urls http://127.0.0.1:2380 \
    --initial-cluster luban205=http://127.0.0.1:2380 >/dev/null
  echo "容器 $C 已创建"
else
  docker start "$C" >/dev/null 2>&1
  echo "容器 $C 已存在，复用并启动"
fi
for _ in 1 2 3 4 5 6 7 8 9 10; do
  ctl endpoint health >/dev/null 2>&1 && break
  sleep 1
done
ctl version
ctl endpoint health
echo

echo "=== 准备：让自有键先回到未持有状态（短租约到期，不删除任何对象）==="
PRE=$(ctl lease grant 1 | awk '{print $2}')
ctl put "$KEY" INIT --lease="$PRE" >/dev/null
for _ in 1 2 3 4 5 6 7 8; do
  PRE_NOW=$(ctl get "$KEY" --print-value-only)
  [ -z "$PRE_NOW" ] && break
  sleep 1
done
echo "自有键当前值=${PRE_NOW:-<empty>}"
echo

echo "=== 场景1：两个客户端争同一把锁（txn 比较 mod=0，即键尚不存在）==="
L1=$(ctl lease grant 8 | awk '{print $2}')
printf 'mod("%s") = "0"\n\nput %s A --lease=%s\n\nget %s\n\n' "$KEY" "$KEY" "$L1" "$KEY" | ctl txn > /tmp/luban205-txn-a.txt 2>&1
A_RESULT=$(head -1 /tmp/luban205-txn-a.txt)
printf 'mod("%s") = "0"\n\nput %s B --lease=%s\n\nget %s\n\n' "$KEY" "$KEY" "$L1" "$KEY" | ctl txn > /tmp/luban205-txn-b.txt 2>&1
B_RESULT=$(head -1 /tmp/luban205-txn-b.txt)
OLD_REV=$(rev)
echo "客户端A的txn结果=$A_RESULT"
echo "客户端B的txn结果=$B_RESULT"
echo "当前持有者=$(ctl get "$KEY" --print-value-only)"
echo "A写入的token(mod_revision)=$OLD_REV"
echo "互斥成立=$(boolean "$([ "$A_RESULT" = SUCCESS ] && [ "$B_RESULT" = FAILURE ] && echo true || echo false)")"
echo

echo "=== 场景2：租约到期，键自动消失，B 重新获取 ==="
echo "到期前查询：$(ctl lease timetolive "$L1" 2>&1 | head -1)"
sleep 9
echo "到期后查询：$(ctl lease timetolive "$L1" 2>&1 | head -1)"
if [ -z "$(ctl get "$KEY" --print-value-only)" ]; then echo "EXPIRED_KEY_GONE=true"; else echo "EXPIRED_KEY_GONE=false"; fi
L2=$(ctl lease grant 8 | awk '{print $2}')
printf 'mod("%s") = "0"\n\nput %s B --lease=%s\n\nget %s\n\n' "$KEY" "$KEY" "$L2" "$KEY" | ctl txn > /tmp/luban205-txn-b2.txt 2>&1
B2_RESULT=$(head -1 /tmp/luban205-txn-b2.txt)
NEW_REV=$(rev)
echo "B重新获取txn结果=$B2_RESULT"
echo "新token(mod_revision)=$NEW_REV"
echo

echo "=== 场景3：fencing——旧 token 被拒，新 token 被接受 ==="
printf 'mod("%s") = "%s"\n\nput %s STALE\n\nget %s\n\n' "$KEY" "$OLD_REV" "$KEY" "$KEY" | ctl txn > /tmp/luban205-stale.txt 2>&1
STALE_RESULT=$(head -1 /tmp/luban205-stale.txt)
printf 'mod("%s") = "%s"\n\nput %s FRESH\n\nget %s\n\n' "$KEY" "$NEW_REV" "$KEY" "$KEY" | ctl txn > /tmp/luban205-fresh.txt 2>&1
FRESH_RESULT=$(head -1 /tmp/luban205-fresh.txt)
echo "旧token($OLD_REV)写入=$STALE_RESULT"
echo "新token($NEW_REV)写入=$FRESH_RESULT"
echo "STALE_FENCED=$(boolean "$([ "$STALE_RESULT" = FAILURE ] && echo true || echo false)")"
echo "FRESH_ACCEPTED=$(boolean "$([ "$FRESH_RESULT" = SUCCESS ] && echo true || echo false)")"
echo "最终值=$(ctl get "$KEY" --print-value-only)"
echo

echo "=== 场景4：失败路径（真实报错与退出码）==="
set +e
ctl --endpoints=http://127.0.0.1:23999 get "$KEY" > /tmp/luban205-e1.txt 2>&1
E1=$?
echo "错误端点：rc=${E1}，$(grep -o 'connection refused' /tmp/luban205-e1.txt | head -1)"
set +e
ctl put "$KEY" C --lease=deadbeefdeadbeef > /tmp/luban205-e2.txt 2>&1
E2=$?
echo "非法租约ID：rc=${E2}，$(head -1 /tmp/luban205-e2.txt)"
echo "旧token被拒：txn结果=${STALE_RESULT}（fencing 生效时必须为 FAILURE）"
echo

echo "=== 可退：只读核对，不写不删 ==="
ctl endpoint health
echo "只读复核最终值=$(ctl get "$KEY" --print-value-only)"
echo "退出码=0（只读核对完成）"

#!/usr/bin/env bash
# 21.11 生产版：真实 etcd 3.5.16 上的租约授予、保活、过期与 fencing。
# 只创建本脚本自有名字的容器与键；同名容器复用；不删除、不清理任何既有对象。
set -u

IMG="${IMG:-quay.io/coreos/etcd:v3.5.16}"
C="luban211-etcd"
KEY="/luban211/owner"

ctl() { docker exec -i "$C" etcdctl "$@"; }
rev() { ctl get "$KEY" -w=json | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d["kvs"][0]["mod_revision"] if d.get("kvs") else "0")'; }
boolean() { if [ "$1" = "true" ]; then echo true; else echo false; fi; }

echo "=== 前置：镜像、容器、版本 ==="
if ! docker image inspect "$IMG" >/dev/null 2>&1; then
  echo "缺少镜像 $IMG。请执行 docker pull $IMG（可换钉死版本 3.5.15 / 3.5.17 后重跑）"
  echo "退出码=2（缺镜像，未联网拉取）"; exit 2
fi
if ! docker ps -a --format '{{.Names}}' | grep -qx "$C"; then
  docker run -d --name "$C" "$IMG" /usr/local/bin/etcd \
    --name luban211 --data-dir /etcd-data \
    --listen-client-urls http://0.0.0.0:2379 --advertise-client-urls http://127.0.0.1:2379 \
    --listen-peer-urls http://0.0.0.0:2380 --initial-advertise-peer-urls http://127.0.0.1:2380 \
    --initial-cluster luban211=http://127.0.0.1:2380 >/dev/null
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

echo "=== 场景1：授租 T=5s，绑定到自有键 ==="
GRANT=$(ctl lease grant 5)
L=$(echo "$GRANT" | awk '{print $2}')
echo "$GRANT"
ctl lease timetolive "$L"
ctl put "$KEY" A --lease="$L"
echo "当前值=$(ctl get "$KEY" --print-value-only)"
OLD_REV=$(rev)
echo "绑定时 mod_revision=$OLD_REV"
echo

echo "=== 场景2：保活期间可读，停掉保活后租约到期 ==="
timeout 3 ctl lease keep-alive "$L" >/dev/null 2>&1 &
KP=$!
sleep 1
if ctl lease timetolive "$L" >/dev/null 2>&1; then echo "保活中LEASE_ALIVE=true"; else echo "保活中LEASE_ALIVE=false"; fi
wait "$KP" 2>/dev/null
sleep 6
echo "到期后租约查询：$(ctl lease timetolive "$L" 2>&1 | head -1)"
if [ -z "$(ctl get "$KEY" --print-value-only)" ]; then echo "到期后KEY_PRESENT=false"; else echo "到期后KEY_PRESENT=true"; fi
echo

echo "=== 场景3：历史修订仍可读，当前值已消失 ==="
HIST=$(ctl get "$KEY" --rev="$OLD_REV" --print-value-only)
NOW=$(ctl get "$KEY" --print-value-only)
echo "旧修订 $OLD_REV 读回=$HIST"
echo "当前读回=${NOW:-<empty>}"
echo "HISTORY_STILL_READABLE=$(boolean "$([ "$HIST" = A ] && echo true || echo false)")"
echo "CURRENT_VALUE_GONE=$(boolean "$([ -z "$NOW" ] && echo true || echo false)")"
echo

echo "=== 场景4：fencing——旧令牌被拒，新令牌可写 ==="
ctl put "$KEY" B >/dev/null
NEW_REV=$(rev)
printf 'mod("%s") = "%s"\n\nput %s OLD\n\nget %s\n\n' "$KEY" "$OLD_REV" "$KEY" "$KEY" | ctl txn > /tmp/luban211-old-txn.txt 2>&1
OLD_RESULT=$(head -1 /tmp/luban211-old-txn.txt)
echo "旧令牌(rev=$OLD_REV)提交结果=$OLD_RESULT"
printf 'mod("%s") = "%s"\n\nput %s FRESH\n\nget %s\n\n' "$KEY" "$NEW_REV" "$KEY" "$KEY" | ctl txn > /tmp/luban211-new-txn.txt 2>&1
NEW_RESULT=$(head -1 /tmp/luban211-new-txn.txt)
echo "新令牌(rev=$NEW_REV)提交结果=$NEW_RESULT"
echo "OLD_FENCED=$(boolean "$([ "$OLD_RESULT" = FAILURE ] && echo true || echo false)")"
echo "NEW_ACCEPTED=$(boolean "$([ "$NEW_RESULT" = SUCCESS ] && echo true || echo false)")"
echo "最终值=$(ctl get "$KEY" --print-value-only)"
echo

echo "=== 场景5：失败路径（每条带真实报错与退出码）==="
set +e
ctl --endpoints=http://127.0.0.1:23999 get "$KEY" >/tmp/luban211-e1.txt 2>&1
E1=$?
echo "错误端点：rc=${E1}，$(grep -o 'connection refused' /tmp/luban211-e1.txt | head -1)"
set +e
ctl lease timetolive "$L" >/tmp/luban211-e2.txt 2>&1
E2=$?
echo "已过期租约续查：rc=${E2}，$(head -1 /tmp/luban211-e2.txt)"
set +e
ctl put "$KEY" C --lease=deadbeefdeadbeef >/tmp/luban211-e3.txt 2>&1
E3=$?
echo "不存在的租约 ID：rc=${E3}，$(head -1 /tmp/luban211-e3.txt)"
echo

echo "=== 可退：只读核对，不写不删 ==="
ctl endpoint health
echo "只读复核 最终值=$(ctl get "$KEY" --print-value-only)"
echo "退出码=0（只读核对完成）"

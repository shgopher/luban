#!/bin/sh
# 在 postgres:16-alpine 容器内执行（sh 标准库 + psql），量：
#   1) 每连接服务端私有内存（RssAnon 增量 / 连接数）
#   2) 非超级用户可用槽位：90 条已有连接后再申请 130 条，成功多少、报错原文
# 用法：docker exec -i -e PGPASSWORD=pg luban651-pg sh -s < pg-conn-probe.sh
export PGPASSWORD=${PGPASSWORD:-pg}

mem() {
  for d in /proc/[0-9]*; do
    [ -r "$d/comm" ] || continue
    if [ "$(cat "$d/comm" 2>/dev/null)" = "postgres" ]; then
      awk -v k="$1" '$1==k":"{print $2}' "$d/status" 2>/dev/null
    fi
  done | awk '{s+=$1} END{printf "%d", s+0}'
}
q() { psql -h 127.0.0.1 -p 5432 -U postgres -d postgres -tAc "$1"; }

q "DROP ROLE IF EXISTS app" >/dev/null 2>&1
q "CREATE ROLE app LOGIN PASSWORD 'app'" >/dev/null 2>&1
q "select 1" >/dev/null 2>&1  # 预热

BASE=$(mem VmRSS); BASE_A=$(mem RssAnon); BASE_S=$(mem RssShmem)
echo "基线：postgres 进程总 RSS=${BASE} KB，RssAnon=${BASE_A} KB，当前连接数=$(q 'select count(*) from pg_stat_activity')，max_connections=$(q 'show max_connections')，superuser_reserved_connections=$(q 'show superuser_reserved_connections')"

# 90 条常驻空闲连接（模拟“每租户 N 条连接”的池化后果）
rm -f /tmp/hold_pids
for i in $(seq 1 90); do
  PGPASSWORD=app psql -h 127.0.0.1 -p 5432 -U app -d postgres -tAc 'select pg_sleep(600)' >/dev/null 2>&1 &
  echo $! >> /tmp/hold_pids
done
sleep 3
MID=$(mem VmRSS); MID_A=$(mem RssAnon); MID_S=$(mem RssShmem)
N=$(q "select count(*) from pg_stat_activity where usename='app'")
echo "打开 90 条应用连接后：VmRSS 合计=${MID} KB（含共享内存重复计入），RssAnon 合计=${MID_A} KB，RssShmem 合计=${MID_S} KB，app 连接数=${N}"
echo "单连接私有内存 ≈ $(( (MID_A-BASE_A)/90 )) KB（RssAnon 增量 / 90）"

# 在此基础上再申请 130 条：观察撞墙位置与报错原文
rm -f /tmp/e* /tmp/try_pids
for i in $(seq 1 130); do
  (PGPASSWORD=app psql -h 127.0.0.1 -p 5432 -U app -d postgres -tAc 'select pg_sleep(120)' >/dev/null 2>/tmp/e$i) &
  echo $! >> /tmp/try_pids
done
# 轮询到 130 次尝试都有结果：失败数（stderr 非空）+ 新增 app 连接数 = 130（最多等 40 秒）
errs=0; ok=0; n=0
while [ $n -lt 40 ]; do
  errs=0
  for f in /tmp/e*; do [ -s "$f" ] && errs=$((errs+1)); done
  app=$(q "select count(*) from pg_stat_activity where usename='app'")
  ok=$((app-90))
  [ $((errs+ok)) -ge 130 ] && break
  sleep 1; n=$((n+1))
done
echo "再申请 130 条连接：成功 ${ok} 条，失败 ${errs} 条"
echo "失败报错原文：$(for f in /tmp/e*; do [ -s "$f" ] && { head -1 "$f"; break; }; done)"
echo "此刻 app 连接数：${app}，总连接数：$(q 'select count(*) from pg_stat_activity')"
q "select pg_terminate_backend(pid) from pg_stat_activity where usename='app'" >/dev/null
sleep 3
echo "连接释放后：VmRSS=$(mem VmRSS) KB，RssAnon=$(mem RssAnon) KB"
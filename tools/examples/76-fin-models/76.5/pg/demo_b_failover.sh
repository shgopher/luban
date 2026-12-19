#!/usr/bin/env bash
# demo_b_failover.sh：异步复制的 RPO 实测、提升、fencing、重建备库、补录后复验
set -uo pipefail
export PAGER=cat
cd "$(dirname "$0")"
P1="docker exec -u postgres luban765-pg1 psql -U postgres -d ledgerdb"
P2="docker exec -u postgres luban765-pg2 psql -U postgres -d ledgerdb"

$P1 -q -c "ALTER SYSTEM SET synchronous_standby_names='';" -c "ALTER SYSTEM SET synchronous_commit='on';" -c "SELECT pg_reload_conf();" >/dev/null
sleep 3
echo "### B1 切换前：异步流复制状态"
$P1 -x -c "SELECT application_name, state, sync_state FROM pg_stat_replication;"

echo "### B2 备库停之前：主库先记 100 笔（幂等键 1..100），等备库追平"
$P1 -v ON_ERROR_STOP=1 -c "DO \$\$ BEGIN FOR n IN 1..100 LOOP INSERT INTO ledger_leg(entry_id,idem_key,account,dc,amount) VALUES (n,'IDEM-'||lpad(n::text,6,'0'),'1001','D',100.00),(n,'IDEM-'||lpad(n::text,6,'0'),'2001','C',100.00); UPDATE gl_total SET balance=balance+100.00 WHERE id=1; END LOOP; END \$\$;"
c=0
for i in $(seq 1 60); do
  c=$($P2 -tAc "SELECT count(*) FROM ledger_leg;")
  [ "$c" = "200" ] && break
  sleep 1
done
echo "备库已收到 legs=$c"

echo "### B3 停掉备库（模拟备库失联），主库继续记 200 笔（101..300）"
docker stop luban765-pg2 >/dev/null
$P1 -v ON_ERROR_STOP=1 -c "DO \$\$ BEGIN FOR n IN 101..300 LOOP INSERT INTO ledger_leg(entry_id,idem_key,account,dc,amount) VALUES (n,'IDEM-'||lpad(n::text,6,'0'),'1001','D',100.00),(n,'IDEM-'||lpad(n::text,6,'0'),'2001','C',100.00); UPDATE gl_total SET balance=balance+100.00 WHERE id=1; END LOOP; END \$\$;"
echo "主库已确认："
$P1 -c "SELECT count(*) AS legs, count(DISTINCT idem_key) AS entries, max(idem_key) AS max_idem FROM ledger_leg;"
$P1 -c "SELECT balance FROM gl_total WHERE id=1;"

echo "### B4 主库宕机（docker kill，模拟断电）并提升备库"
echo "upstream watermark=300"
T0=$(date +%s.%N)
docker kill luban765-pg1 >/dev/null
docker start luban765-pg2 >/dev/null
for i in $(seq 1 120); do
  docker exec luban765-pg2 pg_isready -U postgres >/dev/null 2>&1 && break
  sleep 1
done
docker exec -u postgres luban765-pg2 psql -U postgres -d postgres -tAc "SELECT pg_promote();"
rec=t
for i in $(seq 1 120); do
  rec=$(docker exec -u postgres luban765-pg2 psql -U postgres -d postgres -tAc "SELECT pg_is_in_recovery();" 2>/dev/null || echo t)
  if [ "$rec" = "f" ]; then
    if docker exec -u postgres luban765-pg2 psql -U postgres -d ledgerdb -c "INSERT INTO probe(note) VALUES ('post-promote-write');" >/dev/null 2>&1; then
      break
    fi
  fi
  sleep 0.5
done
T1=$(date +%s.%N)
echo "pg_is_in_recovery=$rec"
awk -v a="$T0" -v b="$T1" 'BEGIN{printf "故障到新主可写耗时(RTO 提升段) = %.2f 秒\n", b-a}'

echo "### B5 提升后跑 3 项账务校验（watermark=300）"
docker exec -i -u postgres luban765-pg2 psql -U postgres -d ledgerdb -v watermark=300 < check_ledger.sql

echo "### B6 fencing：断网隔离旧主，再启动旧主（只读检查），确认 200 笔还在"
docker network disconnect luban765-net luban765-pg1
docker start luban765-pg1 >/dev/null
for i in $(seq 1 120); do
  docker exec luban765-pg1 pg_isready -U postgres >/dev/null 2>&1 && break
  sleep 1
done
docker exec -u postgres luban765-pg1 psql -U postgres -d ledgerdb -c "SELECT count(*) AS legs, count(DISTINCT idem_key) AS entries, max(idem_key) AS max_idem FROM ledger_leg;"
docker exec -u postgres luban765-pg1 psql -U postgres -d ledgerdb -c "SELECT balance FROM gl_total WHERE id=1;"
docker exec -u postgres luban765-pg1 psql -U postgres -d ledgerdb -c "\copy (SELECT entry_id,idem_key,account,dc,amount FROM ledger_leg WHERE split_part(idem_key,'-',2)::int > 100 ORDER BY leg_id) TO '/tmp/missing-legs.csv' CSV"
docker cp luban765-pg1:/tmp/missing-legs.csv /root/luban765/missing-legs.csv >/dev/null
echo "从旧主导出差额行数: $(wc -l < /root/luban765/missing-legs.csv) (200 笔 × 一借一贷 2 行，无表头)"

echo "### B7 把旧主重建为新主的备库（pg_basebackup），确认回切路径可用"
docker rm -f luban765-pg1 >/dev/null
docker volume rm luban765-pg1data >/dev/null
docker volume create luban765-pg1data >/dev/null
PG2_IP=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' luban765-pg2)
docker run -d --name luban765-pg1-boot --network luban765-net -v luban765-pg1data:/var/lib/postgresql/data postgres:16-alpine sleep 600 >/dev/null
sleep 2
for attempt in 1 2 3; do
  if docker exec -u postgres luban765-pg1-boot env PGPASSWORD=repl_pw pg_basebackup -h "$PG2_IP" -U replicator \
      -D /var/lib/postgresql/data -Fp -Xs -P -R 2>&1 | tail -2; then
    [ -f /dev/null ] || true
    break
  fi
  echo "pg_basebackup 第 $attempt 次失败，重试"
  docker exec -u postgres luban765-pg1-boot bash -c 'rm -rf /var/lib/postgresql/data/*'
  sleep 3
done
docker rm -f luban765-pg1-boot >/dev/null
docker run -d --name luban765-pg1 --network luban765-net --network-alias pg1 \
  -v luban765-pg1data:/var/lib/postgresql/data postgres:16-alpine -c shared_buffers=64MB >/dev/null
for i in $(seq 1 120); do
  docker exec luban765-pg1 pg_isready -U postgres >/dev/null 2>&1 && break
  sleep 1
done
echo -n "新备库 pg_is_in_recovery="
docker exec -u postgres luban765-pg1 psql -U postgres -d postgres -tAc "SELECT pg_is_in_recovery();"
docker exec -u postgres luban765-pg2 psql -U postgres -d postgres -x -c "SELECT application_name, state, sync_state FROM pg_stat_replication;"

echo "### B8 从旧主导出的差额回灌新主，再跑 3 项校验"
docker cp /root/luban765/missing-legs.csv luban765-pg2:/tmp/missing-legs.csv >/dev/null
docker exec -u postgres luban765-pg2 psql -U postgres -d ledgerdb -c "\copy ledger_leg(entry_id,idem_key,account,dc,amount) FROM '/tmp/missing-legs.csv' CSV"
docker exec -u postgres luban765-pg2 psql -U postgres -d ledgerdb -c "UPDATE gl_total SET balance = balance + 20000.00 WHERE id = 1;"
docker exec -i -u postgres luban765-pg2 psql -U postgres -d ledgerdb -v watermark=300 < check_ledger.sql
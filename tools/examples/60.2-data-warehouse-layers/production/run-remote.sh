#!/bin/bash
# 60.2 生产版：PostgreSQL 16 + dbt-core 1.8.7 / dbt-postgres 1.8.2（远程 Docker 实跑脚本）
set -u
PG=luban602-pg
NET=luban602-net
DBT_IMAGE=luban602-dbt:1.8.7
PROJ=/tmp/luban602/production
run_dbt() {
  docker run --rm --network "$NET" -v "$PROJ":/dbt -w /dbt \
    -e DBT_PROFILES_DIR=/dbt -e DBT_PGHOST="$PG" -e DBT_PGUSER=postgres -e DBT_PGPASSWORD=luban602pass \
    "$DBT_IMAGE" dbt "$@"
}
q() { docker exec "$PG" psql -U postgres -d warehouse -c "$1"; }
qt() { docker exec "$PG" psql -U postgres -d warehouse -tAc "$1"; }

echo "=== 0. 环境 ==="
uname -a
docker --version
docker images --format '{{.Repository}}:{{.Tag}}' | grep -E '^(python|postgres|luban602-dbt)' | sort

echo
echo "=== 1. 原理版：python:3.11-slim 跑 SQLite 四层 ==="
docker run --rm --network none -v /tmp/luban602/principle:/work:ro -w /work python:3.11-slim python3 warehouse_layers.py
echo "EXIT=$?"

docker rm -f "$PG" >/dev/null 2>&1 || true
docker network rm "$NET" >/dev/null 2>&1 || true
docker network create "$NET" >/dev/null

echo
echo "=== 2. 起 PostgreSQL 16 ==="
docker run -d --name "$PG" --network "$NET" \
  -e POSTGRES_PASSWORD=luban602pass -e POSTGRES_DB=warehouse postgres:16-alpine >/dev/null
for i in $(seq 1 90); do
  docker exec "$PG" psql -U postgres -d warehouse -tAc "select 1" >/dev/null 2>&1 && break
  sleep 1
done
qt "select version();" | cut -c1-80
docker exec "$PG" psql -U postgres -d warehouse -q -c "create schema raw;"

echo
echo "=== 3. 灌入第一批+第二批 ODS（16 行）==="
docker exec -i "$PG" psql -U postgres -d warehouse -q < "$PROJ/seed/seed_batch12.sql"
echo "raw.ods_orders rows=$(qt 'select count(*) from raw.ods_orders;')"

echo
echo "=== 4. 镜像内版本 ==="
docker run --rm "$DBT_IMAGE" sh -c 'python --version; pip show dbt-core dbt-postgres | grep -E "^(Name|Version):"' 

echo
echo "=== 5. dbt run（首次全量建四层）==="
run_dbt run
echo "dbt run EXIT=$?"

echo
echo "=== 6. 查询 DWD / DWS / ADS 与 ODS 直查 ==="
q "select order_id, round(amount_cents/100.0,2) as amount_yuan, status, dt from analytics.dwd_trade_order_di order by order_id;"
q "select dt, paid_orders, round(gmv_cents/100.0,2) as gmv_yuan, round(refund_cents/100.0,2) as refund_yuan, round(net_cents/100.0,2) as net_yuan from analytics.dws_trade_sales_1d order by dt;"
q "select dt, gmv_yuan, net_yuan, refund_rate from analytics.ads_trade_gmv_1d order by dt;"
q "select count(*) as rows_cnt, round(sum(amount_cents)/100.0,2) as gmv_yuan from raw.ods_orders where status='paid';"

echo
echo "=== 7. dbt test（12 条数据测试：11 条列级/关系断言 + 1 条自定义 SQL）==="
run_dbt test
echo "dbt test EXIT=$?"

echo
echo "=== 8. 幂等重跑：再跑一次 dbt run，比较 ADS 校验和 ==="
H1=$(qt "select md5(string_agg(dt||','||gmv_yuan||','||net_yuan||','||refund_rate, ';' order by dt)) from analytics.ads_trade_gmv_1d;")
run_dbt run
H2=$(qt "select md5(string_agg(dt||','||gmv_yuan||','||net_yuan||','||refund_rate, ';' order by dt)) from analytics.ads_trade_gmv_1d;")
echo "ADS md5 before=$H1"
echo "ADS md5 after =$H2"

echo
echo "=== 9. 灌入第三批：迟到退款 o2/o5 与新支付 o9 ==="
docker exec -i "$PG" psql -U postgres -d warehouse -q < "$PROJ/seed/seed_batch3.sql"
echo "raw.ods_orders rows=$(qt 'select count(*) from raw.ods_orders;')"

echo
echo "=== 10. 失败路径 A：只重算 10-04（lookback_from=2026-10-04）==="
run_dbt run --vars '{"lookback_from": "2026-10-04"}'
echo "dbt run EXIT=$?"
q "select dt, gmv_yuan, net_yuan, refund_rate from analytics.ads_trade_gmv_1d order by dt;"

echo
echo "=== 11. 修正回溯窗口为 2026-10-01，重算受影响分区 ==="
run_dbt run
echo "dbt run EXIT=$?"
q "select dt, gmv_yuan, net_yuan, refund_rate from analytics.ads_trade_gmv_1d order by dt;"
q "select dt, paid_orders, round(gmv_cents/100.0,2) as gmv_yuan, round(refund_cents/100.0,2) as refund_yuan, round(net_cents/100.0,2) as net_yuan from analytics.dws_trade_sales_1d order by dt;"
q "select round(sum(gmv_yuan),2) as gross, round(sum(net_yuan),2) as net from analytics.ads_trade_gmv_1d;"
q "select round(sum(amount_cents)/100.0,2) as direct_ods_gmv from raw.ods_orders where status='paid';"

echo
echo "=== 12. 失败路径 B：上游出现未登记状态 refund_pending，dbt test 拦截 ==="
docker exec "$PG" psql -U postgres -d warehouse -q -c "insert into raw.ods_orders values ('o_bad','u9',1000,'refund_pending','2026-10-06T03:00:00','2026-10-04','2026-10-06T03:00');"
run_dbt run --select dwd_trade_order_di --vars '{"lookback_from": "2026-10-01"}'
echo "dbt run EXIT=$?"
run_dbt test --select dwd_trade_order_di
echo "dbt test EXIT=$?"

echo
echo "=== 13. 清理注入的坏行并复验 ==="
docker exec "$PG" psql -U postgres -d warehouse -q -c "delete from raw.ods_orders where order_id='o_bad';"
run_dbt run --select dwd_trade_order_di
run_dbt test --select dwd_trade_order_di
echo "dbt test EXIT=$?"

echo
echo "=== 14. 可退：手工改坏 DWS/ADS，再 --full-refresh 从 DWD 重建 ==="
docker exec "$PG" psql -U postgres -d warehouse -q -c "update analytics.dws_trade_sales_1d set net_cents=999999 where dt='2026-10-01'; update analytics.ads_trade_gmv_1d set net_yuan=9999.99 where dt='2026-10-01';"
echo "-- 改坏后："
q "select dt, gmv_yuan, net_yuan, refund_rate from analytics.ads_trade_gmv_1d order by dt;"
run_dbt run --full-refresh --select dws_trade_sales_1d ads_trade_gmv_1d
echo "dbt run --full-refresh EXIT=$?"
echo "-- 重建后："
q "select dt, gmv_yuan, net_yuan, refund_rate from analytics.ads_trade_gmv_1d order by dt;"

echo
echo "=== 15. 结束 ==="

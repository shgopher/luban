#!/usr/bin/env bash
# 46.8 生产版完整演示：dbt-core 1.12.8 + dbt-duckdb 1.11.1 + DuckDB
# 依赖：pip3 install dbt-duckdb（含 dbt-core、duckdb）；Go 不需要。
# 用法：./run.sh          （在本目录执行；产物 shop.duckdb 用完可删）
set -euo pipefail
cd "$(dirname "$0")"

ROUND1='id,amount,status,is_deleted,updated_at
1001,129.00,PAID,0,2026-12-01 09:05:00
1002,58.50,PAID,0,2026-12-01 10:12:00
1003,260.00,PENDING,0,2026-12-01 11:30:00'

ROUND2='id,amount,status,is_deleted,updated_at
1001,129.00,PAID,0,2026-12-01 09:05:00
1002,58.50,PAID,0,2026-12-01 10:12:00
1003,260.00,CANCELLED,0,2026-12-02 08:41:00
1004,99.00,PAID,0,2026-12-02 09:15:00
1005,45.00,PAID,1,2026-12-02 10:02:00'

q() { python3 -c "
import duckdb
con = duckdb.connect('shop.duckdb', read_only=True)
for r in con.execute('$1').fetchall(): print(r)
"; }

echo "########## P1 第一轮：全量起步 ##########"
rm -f shop.duckdb
printf '%s\n' "$ROUND1" > seeds/raw_orders.csv
dbt seed --profiles-dir . 2>&1 | grep "Done."
dbt run  --profiles-dir . 2>&1 | grep "Done."
q "select order_id, amount, status, updated_at from marts.fct_orders order by order_id"

echo "########## P2 第二轮：增量（1003 取消、1004 新增、1005 软删除）##########"
printf '%s\n' "$ROUND2" > seeds/raw_orders.csv
dbt seed --profiles-dir . 2>&1 | grep "Done."
dbt run  --profiles-dir . 2>&1 | grep "Done."
q "select order_id, amount, status, updated_at from marts.fct_orders order by order_id"
echo "软删除的 1005：ODS 层 ->" ; q "select id, is_deleted from raw.raw_orders where id=1005"
echo "事实表里 1005 的行数 ->" ; q "select count(*) from marts.fct_orders where order_id=1005"

echo "########## P3 幂等空跑（无新数据再跑一次）##########"
dbt run --profiles-dir . 2>&1 | grep "Done."
q "select count(*) from marts.fct_orders"

echo "########## P4 dbt test 门禁 ##########"
dbt test --profiles-dir . 2>&1 | grep "Done."

echo "########## F1 失败路径：上游重复同步 1004（第二遍金额 990.00）##########"
printf '1004,990.00,PAID,0,2026-12-02 11:00:00\n' >> seeds/raw_orders.csv
dbt seed --profiles-dir . 2>&1 | grep "Done."
dbt run  --profiles-dir . 2>&1 | grep "Done."
echo "dbt test 应报 unique FAIL（预期失败，退出码 1 属正常）："
dbt test --profiles-dir . 2>&1 | grep -E "FAIL|Done." | tail -3 || true
echo "事实表里的 1004（真实金额被重复覆盖）："
q "select order_id, amount, updated_at from marts.fct_orders where order_id=1004"

echo "########## 可退：修正源头后 full-refresh 重建 ##########"
printf '%s\n' "$ROUND2" > seeds/raw_orders.csv
dbt seed --profiles-dir . 2>&1 | grep "Done."
dbt run --full-refresh --profiles-dir . 2>&1 | grep "Done."
dbt test --profiles-dir . 2>&1 | grep "Done."
q "select order_id, amount, status from marts.fct_orders order by order_id"
echo "########## 结束 ##########"

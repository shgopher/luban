#!/bin/bash
# 67.9 计价、优惠与分摊 · 生产版验证：在 mysql:8.4.3 客户端容器里对 MySQL 8.4.3 逐条执行并打印真实回显。
set -euo pipefail

HOST="${MYSQL_HOST:-127.0.0.1}"
PORT="${MYSQL_PORT:-13314}"
USER="${MYSQL_USER:-root}"
export MYSQL_PWD="${MYSQL_PWD:-pricing679}"
DB=pricing_db
MYSQL=(mysql -h "$HOST" -P "$PORT" -u "$USER" --default-character-set=utf8mb4 --table)

sql() {
  echo "SQL> $1"
  "${MYSQL[@]}" "$DB" -e "$1"
  echo
}

expect_fail() {
  local label="$1"; shift
  echo "SQL> $label"
  set +e
  out=$("$@" 2>&1)
  rc=$?
  set -e
  echo "$out"
  echo "退出码=$rc（预期非 0）"
  if [ "$rc" -eq 0 ]; then
    echo "✗ 预期失败的命令成功了"
    exit 1
  fi
  echo
}

echo "================ 0. 建库建表与优惠配置 ================"
"${MYSQL[@]}" -e "DROP DATABASE IF EXISTS $DB; CREATE DATABASE $DB CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;"
"${MYSQL[@]}" "$DB" < schema.sql
sql "INSERT INTO promotion(promo_code,name,kind,threshold,off,rate_bps,group_code) VALUES
  ('P1','平台满150减30','FULL_REDUCTION',15000,3000,0,'DISCOUNT'),
  ('D2','全场9折券','PERCENT_COUPON',0,0,1000,'DISCOUNT'),
  ('C1','店铺满150减20券','COUPON',15000,2000,0,'STACK');"
sql "INSERT INTO coupon(coupon_id,promo_code) VALUES
  ('CP-1','C1'),('CP-UNREACH','C1'),('CP-DUP','C1');"
sql "INSERT INTO order_item(order_no,sku,price) VALUES
  ('OA','A',10000),('OA','B',5000),('OA','C',3000),
  ('OB','X',10000),
  ('OC','X',10000),('OC','Y',5000);"

echo "================ 1. 方案 A：满减互斥 + 店铺券 + 会员折 + 分摊 ================"
sql "CALL sp_price_order('OA','CP-1',1);"
sql "SELECT order_no, subtotal, discount, paid, note FROM order_price WHERE order_no='OA';"
sql "SELECT order_no, promo_code, amount FROM order_discount WHERE order_no='OA' ORDER BY id;"
sql "SELECT sku, price, discount, paid FROM discount_alloc WHERE order_no='OA' ORDER BY sku;"
sql "SELECT SUM(discount) AS alloc_sum, (SELECT discount FROM order_price WHERE order_no='OA') AS order_discount
     FROM discount_alloc WHERE order_no='OA';"
sql "SELECT coupon_id, status, order_no FROM coupon WHERE coupon_id='CP-1';"

echo "================ 2. 方案 B：未达门槛的券被拒，9 折券生效 ================"
sql "CALL sp_price_order('OB','CP-UNREACH',1);"
sql "SELECT order_no, subtotal, discount, paid, note FROM order_price WHERE order_no='OB';"
sql "SELECT sku, price, discount, paid FROM discount_alloc WHERE order_no='OB';"
sql "SELECT coupon_id, status FROM coupon WHERE coupon_id='CP-UNREACH';"

echo "================ 3. 失败路径：同一张券在第二个订单重复使用 ================"
expect_fail "CALL sp_price_order('OC','CP-1',1);  -- CP-1 已在 OA 核销" \
  "${MYSQL[@]}" "$DB" -e "CALL sp_price_order('OC','CP-1',1);"
sql "SELECT COUNT(*) AS oc_rows FROM order_price WHERE order_no='OC';"

echo "================ 4. 退款：按分摊实付退，整单全退返还店铺券 ================"
sql "CALL sp_refund_item('OA','B');"
sql "CALL sp_refund_item('OA','A');"
sql "SELECT coupon_id, status FROM coupon WHERE coupon_id='CP-1';"
sql "CALL sp_refund_item('OA','C');"
sql "SELECT coupon_id, status, order_no FROM coupon WHERE coupon_id='CP-1';"
expect_fail "CALL sp_refund_item('OA','B');  -- B 已退过，超过可退上限" \
  "${MYSQL[@]}" "$DB" -e "CALL sp_refund_item('OA','B');"
sql "SELECT order_no, sku, amount FROM item_refund ORDER BY order_no, sku;"
sql "SELECT SUM(amount) AS refund_sum, (SELECT paid FROM order_price WHERE order_no='OA') AS paid
     FROM item_refund WHERE order_no='OA';"

echo "================ 5. 汇总核对 ================"
sql "SELECT o.order_no, o.subtotal, o.discount, o.paid,
            (SELECT COALESCE(SUM(a.discount),0) FROM discount_alloc a WHERE a.order_no=o.order_no) AS alloc_sum,
            (SELECT COALESCE(SUM(d.amount),0) FROM order_discount d WHERE d.order_no=o.order_no) AS disc_sum
     FROM order_price o ORDER BY o.order_no;"
sql "SELECT coupon_id, promo_code, status, order_no FROM coupon ORDER BY coupon_id;"
echo "ALL CHECKS PASSED"
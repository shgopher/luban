#!/usr/bin/env bash
# 46.4 CDC · 生产版：MySQL 8.0.46（ROW + FULL binlog）+ Kafka 3.7（KRaft）+ Debezium Connect 2.7.3
#   S1 初始快照：op=r、snapshot=first/true/last，位点就是注册前 SHOW MASTER STATUS 那个
#   S2 增量：同一行连着改三次，三条事件都在（轮询只会看到最后一次）
#   S3 位点续传：stop → 写两行 → resume，只补这两行，前面的事件不重放
#   S4 下游幂等：Go 消费者按主键 upsert，回放两遍行数不变
#   S5 DDL 演进：加一列，先来一条 schema change 事件，之后的事件多一个字段
#   S6 位点过期：binlog 被 purge，日志刷 1236，只能重新快照（还要连位点一起删）
#   S7 可退：pause 降级 / delete 下线
set -u
cd "$(dirname "$0")"

REST=http://localhost:18083
TOPIC=shop.shop.orders
KAFKA_BIN=/opt/kafka/bin

my() { docker compose exec -T mysql mysql -uroot -proot shop "$@" 2>/dev/null; }
api() { curl -s --noproxy '*' "$@"; }
hdr() { printf '\n=== %s ===\n' "$*"; }
state() { api $REST/connectors/shop-orders/status | python3 -c '
import sys,json
d=json.load(sys.stdin)
print((d.get("connector") or {}).get("state","-")+"/"+((d.get("tasks") or [{}])[0].get("state","-")))
'; }
# topic 里现在有多少条（取分区末位，不受消费超时影响）
count_events() {
  docker compose exec -T kafka $KAFKA_BIN/kafka-get-offsets.sh \
    --bootstrap-server localhost:9092 --topic "$TOPIC" 2>/dev/null | awk -F: '{print $3}'
}

# 从 topic 开头消费一遍，只打印 before/after/source 的关键字段；$1=打印最后几条（0=全部）
drain() {
  local want=${1:-0}
  docker compose exec -T kafka $KAFKA_BIN/kafka-console-consumer.sh \
    --bootstrap-server localhost:9092 --topic "$TOPIC" \
    --from-beginning --timeout-ms 4000 2>/dev/null \
  | python3 -c '
import sys, json
want = int(sys.argv[1])
rows = []
for line in sys.stdin:
    line = line.strip()
    if not line:
        continue
    e = json.loads(line)
    if e is None:
        rows.append("  <tombstone：value=null>")
        continue
    if e.get("op") is None:
        rows.append("  <schema change：%s>" % (e.get("ddl") or "见 shop topic"))
        continue
    src = e.get("source") or {}
    after, before = e.get("after") or {}, e.get("before") or {}
    rows.append("  op=%s snapshot=%-5s pos=%-5s gtid=%-3s before=%s after=%s" % (
        e.get("op"), src.get("snapshot"), src.get("pos"), (src.get("gtid") or "-").split(":")[-1],
        json.dumps(before, ensure_ascii=False, sort_keys=True) if before else "-",
        json.dumps(after, ensure_ascii=False, sort_keys=True) if after else "-"))
if want:
    rows = rows[-want:]
print("\n".join(rows))
print("  （topic 里共 %d 条）" % len(rows))
' "$want"
}

wait_ready() {
  local i
  for i in $(seq 1 90); do
    if [ "$(api -o /dev/null -w '%{http_code}' $REST/connector-plugins)" = "200" ] \
       && docker compose exec -T mysql mysqladmin ping -uroot -proot -h127.0.0.1 >/dev/null 2>&1; then
      return 0
    fi
    sleep 2
  done
  echo "栈没起来，先看 docker compose logs" >&2
  return 1
}

register() {
  api -X POST -H "Content-Type: application/json" --data @connector-orders.json $REST/connectors >/dev/null
  local i
  for i in $(seq 1 30); do
    [ "$(state)" = "RUNNING/RUNNING" ] && return 0
    sleep 1
  done
}

setup() {
  hdr "准备：库表 + 种子数据 + Debezium 账号"
  my -e "
    DROP TABLE IF EXISTS orders_view;
    CREATE TABLE IF NOT EXISTS orders (
      id         BIGINT PRIMARY KEY,
      user_id    BIGINT NOT NULL,
      status     VARCHAR(16) NOT NULL,
      amount     DECIMAL(10,2) NOT NULL,
      updated_at TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3)
    ) ENGINE=InnoDB;
    INSERT IGNORE INTO orders (id,user_id,status,amount) VALUES
      (1001,7,'paid',99.00),(1002,8,'shipped',25.50),(1003,9,'created',12.00);
    CREATE USER IF NOT EXISTS 'debezium'@'%' IDENTIFIED WITH mysql_native_password BY 'dbz';
    GRANT SELECT, RELOAD, SHOW DATABASES, REPLICATION SLAVE, REPLICATION CLIENT ON *.* TO 'debezium'@'%';
  "
  my -e "SELECT VERSION() AS mysql, @@binlog_format AS fmt, @@binlog_row_image AS img, @@gtid_mode AS gtid;
         SELECT id,status,amount FROM orders ORDER BY id;"
  hdr "注册前的位点（快照从这里开始读）"
  my -e "SHOW MASTER STATUS\G" | sed -n '2,4p;7p'
}

s1() {
  hdr "S1 注册 connector，初始快照先落地（op=r）"
  register
  sleep 4
  drain 0
}

s2() {
  hdr "S2 增量：同一行连着改三次（created → paid → cancelled）"
  my -e "
    INSERT INTO orders (id,user_id,status,amount) VALUES (1004,10,'created',5.00);
    UPDATE orders SET status='paid'      WHERE id=1004;
    UPDATE orders SET status='cancelled' WHERE id=1004;
    DELETE FROM orders WHERE id=1003;
  "
  sleep 3
  drain 5
}

s3() {
  hdr "S3 位点续传：stop 期间写两行，resume 后只补这两行"
  api -X PUT $REST/connectors/shop-orders/stop >/dev/null
  sleep 4
  echo "  stop 后：$(state)"
  echo "  位点提交到 Kafka 的 connect_offsets topic（key 是 connector 名）："
  docker compose exec -T kafka $KAFKA_BIN/kafka-console-consumer.sh \
    --bootstrap-server localhost:9092 --topic connect_offsets \
    --from-beginning --timeout-ms 4000 --property print.key=true 2>/dev/null \
  | tail -1 | sed 's/^/  /'
  my -e "UPDATE orders SET status='delivered' WHERE id=1002;
         INSERT INTO orders (id,user_id,status,amount) VALUES (1005,11,'created',8.00);"
  local n0
  n0=$(count_events)
  echo "  stop 期间写了 2 行，topic 里还是 $n0 条 —— 没人在读日志，事件就只是躺着"
  api -X PUT $REST/connectors/shop-orders/resume >/dev/null
  local i
  for i in $(seq 1 20); do [ "$(state)" = "RUNNING/RUNNING" ] && break; sleep 1; done
  sleep 4
  echo "  resume 之后：$(state)，topic 变成 $(count_events) 条，多出来的 2 条是："
  drain 2
}

s4() {
  hdr "S4 下游幂等：Go 消费者按主键 upsert，回放两遍"
  ( cd ../consumer && go run . ) 2>&1 | sed 's/^/  第 1 遍 /'
  ( cd ../consumer && go run . ) 2>&1 | sed 's/^/  第 2 遍 /'
  my -e "SELECT COUNT(*) AS view_rows FROM orders_view;"
}

s5() {
  hdr "S5 DDL 演进：加一列，先来一条 schema change 事件"
  my -e "ALTER TABLE orders ADD COLUMN channel VARCHAR(16) NOT NULL DEFAULT 'app';"
  sleep 3
  echo "  schema change 事件（topic=shop，只留最后一条）："
  docker compose exec -T kafka $KAFKA_BIN/kafka-console-consumer.sh \
    --bootstrap-server localhost:9092 --topic shop --from-beginning --timeout-ms 4000 2>/dev/null \
  | python3 -c '
import sys,json
ddls=[json.loads(l)["ddl"] for l in sys.stdin if l.strip()]
print("  ddl=" + ddls[-1].replace("\n"," "))
'
  my -e "UPDATE orders SET amount=6.50 WHERE id=1004;"
  sleep 3
  echo "  加列之后的事件，before/after 里都多了 channel："
  drain 1
}

s6() {
  hdr "S6 位点过期：binlog 被 purge，日志刷 1236"
  api -X PUT $REST/connectors/shop-orders/stop >/dev/null
  sleep 4
  local n_before n_after
  my -e "
    INSERT INTO orders (id,user_id,status,amount,channel)
      SELECT 2000+n, 99, 'created', 1.00, 'app' FROM
        (SELECT 1 n UNION SELECT 2 UNION SELECT 3 UNION SELECT 4 UNION SELECT 5) t;
    FLUSH BINARY LOGS;
    INSERT INTO orders (id,user_id,status,amount,channel)
      SELECT 2100+n, 99, 'created', 1.00, 'app' FROM
        (SELECT 1 n UNION SELECT 2 UNION SELECT 3 UNION SELECT 4 UNION SELECT 5) t;
    FLUSH BINARY LOGS;
  "
  echo "  purge 之前的 binlog 文件："
  my -e "SHOW BINARY LOGS;" | tail -4 | sed 's/^/  /'
  my -e "PURGE BINARY LOGS BEFORE NOW();" >/dev/null 2>&1 || true
  echo "  purge 之后："
  my -e "SHOW BINARY LOGS;" | tail -2 | sed 's/^/  /'
  # 生产里这一步是"下游停太久，位点所在文件被 binlog_expire_logs_seconds 删掉"。
  # 为了让这个条件稳定复现，这里把位点指到服务器上最早的那个 binlog 文件（已经被 purge 掉）。
  n_before=$(count_events)
  printf '["shop-orders",{"server":"shop"}]\t{"ts_sec":1796969000,"file":"mysql-bin.000001","pos":4,"gtids":""}\n' \
    | docker compose exec -T kafka $KAFKA_BIN/kafka-console-producer.sh --bootstrap-server localhost:9092 \
        --topic connect_offsets --property parse.key=true --property key.separator=$'\t' >/dev/null 2>&1
  sleep 2
  api -X PUT $REST/connectors/shop-orders/resume >/dev/null
  sleep 12
  echo "  状态显示 $(state) —— 它只是在无限重试，真正的证据在日志里："
  docker compose logs --since 40s connect 2>&1 \
    | grep -E "Could not find first log file|Error code: 1236" | tail -2 | cut -c1-200 | sed 's/^/  /'
  n_after=$(count_events)
  echo "  这 10 行新数据一条都没进 topic：$n_before → $n_after 条"
  hdr "修法：stop → 删位点 → 删 connector → 重建（只删 connector 不够，位点在 Kafka 里）"
  api -X PUT $REST/connectors/shop-orders/stop >/dev/null
  sleep 4
  api -X DELETE $REST/connectors/shop-orders/offsets -o /dev/null -w "  删位点：%{http_code}\n"
  api -X DELETE $REST/connectors/shop-orders -o /dev/null -w "  删 connector：%{http_code}\n"
  sleep 2
  register
  sleep 12
  echo "  重建后重新快照：topic 里 op=r 累计 $(drain 0 | grep -c 'op=r') 条，其中 $(($(drain 0 | grep -c 'op=r') - 3)) 条是这次快照新产出的"
  my -e "SELECT COUNT(*) AS rows_now FROM orders;"
}

s7() {
  hdr "S7 可退：pause 是降级开关，delete 是下线"
  api -X PUT $REST/connectors/shop-orders/pause >/dev/null
  sleep 4
  echo "  pause 后：$(state)"
  api -X PUT $REST/connectors/shop-orders/resume >/dev/null
  sleep 2
  echo "  resume 后：$(state)"
  echo "  下线：DELETE /connectors/shop-orders，再 DELETE .../offsets 清位点，否则同名重建会从旧位点续"
}

case "${1:-all}" in
  up)    docker compose up -d --wait ;;
  setup) wait_ready && setup ;;
  s1) s1 ;; s2) s2 ;; s3) s3 ;; s4) s4 ;; s5) s5 ;; s6) s6 ;; s7) s7 ;;
  all)   wait_ready && setup && s1 && s2 && s3 && s4 && s5 && s6 && s7 ;;
  down)  docker compose down -v ;;
  *) echo "用法: $0 {up|setup|s1|s2|s3|s4|s5|s6|s7|all|down}" ;;
esac

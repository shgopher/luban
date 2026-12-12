#!/usr/bin/env bash
# 46.0 CDC 上手 · 生产版：Linux 真机上把 MySQL → Debezium → Kafka 装起连验退跑通、跑坏
# 用法：cd 到本目录后 bash run.sh（输出重定向到 raw.txt 再取回）
# 版本钉死：mysql:8.4.6 / apache/kafka:3.7.0 / debezium/connect:2.7.3.Final
set -u
cd "$(dirname "$0")"
exec 2>&1

REST=http://localhost:18084
TOPIC=dbz460.shop.orders
KBIN=/opt/kafka/bin
t0=$(date +%s)

hdr() { printf '\n=== %s ===\n' "$*"; }
api() { curl -s --noproxy '*' --max-time 60 "$@"; }
my() { timeout 60 docker compose exec -T mysql mysql -uroot -proot shop "$@" 2>/dev/null; }
kafka() { local cmd=$1; shift; timeout 120 docker compose exec -T kafka "$KBIN/$cmd" "$@" 2>/dev/null; }
alive() { docker ps --format '{{.Names}}' | grep -qx "$1"; }
die() { echo "FATAL: $*"; docker compose ps 2>/dev/null; docker compose logs --tail 20 2>/dev/null; exit 9; }
state() {
  api "$REST/connectors/$1/status" | python3 -c '
import sys,json
try: d=json.load(sys.stdin)
except Exception: print("no-json"); raise SystemExit
print((d.get("connector") or {}).get("state","-")+"/"+((d.get("tasks") or [{}])[0].get("state","-")))' 2>/dev/null || echo no-json
}
count_topic() {
  kafka kafka-get-offsets.sh --bootstrap-server localhost:9092 --topic "$TOPIC" | awk -F: '{s+=$3} END{print s+0}'
}
wait_state() {
  local name=$1 want=$2 i
  for i in $(seq 1 40); do
    alive cdc46lab-connect-1 || die "connect 容器没了，可能被并行实验清理掉"
    [ "$(state "$name")" = "$want" ] && return 0
    sleep 2
  done
  echo "WARN: $name 40 次轮询仍是 $(state "$name")"
  return 1
}
register() { # $1=json 文件 $2=connector 名
  local code
  code=$(api -o /tmp/post.out -w '%{http_code}' -X POST -H 'Content-Type: application/json' --data @"$1" "$REST/connectors")
  if [ "$code" != 201 ]; then
    echo "POST 失败 HTTP $code：$(head -c 400 /tmp/post.out)"
    return 1
  fi
  wait_state "$2" RUNNING/RUNNING
}
drain() {
  local want=${1:-0}
  # 直接读 broker 的分区日志文件（kafka 镜像里 log.dirs=/tmp/kafka-logs）：
  # 不经消费组、不受消费者启动时间影响，每条记录都会打印出来。
  kafka kafka-dump-log.sh --files "/tmp/kafka-logs/$TOPIC-0/00000000000000000000.log" --print-data-log \
  | python3 -c '
import sys,json
want=int(sys.argv[1]); rows=[]; n=0
for line in sys.stdin:
    if "| offset:" not in line or "payload:" not in line: continue
    v=line.split("payload:",1)[1].strip()
    if v in ("", "null"):
        n+=1; rows.append("  <tombstone：value=null，删行的结束标记>"); continue
    try: e=json.loads(v)
    except Exception: continue
    if e.get("op") is None: continue
    n+=1; s=e.get("source") or {}
    b=e.get("before") or {}; a=e.get("after") or {}
    rows.append("  op=%s snapshot=%-5s pos=%-6s gtid=%-3s before=%s after=%s" % (
      e["op"], s.get("snapshot") or "-", s.get("pos") or "-", (s.get("gtid") or "-").split(":")[-1],
      json.dumps(b,ensure_ascii=False,sort_keys=True) if b else "-",
      json.dumps(a,ensure_ascii=False,sort_keys=True) if a else "-"))
if want: rows=rows[-want:]
print("\n".join(rows)); print("  （topic 里共 %d 条变更事件）" % n)' "$want"
}

hdr 'S0 环境交代'
uname -srm
docker --version
docker compose version
free -m | head -2

hdr 'S1 装：三个镜像已拉好，钉死版本'
docker images --format '{{.Repository}}:{{.Tag}} {{.Size}}' | grep -E 'mysql:8\.0\.46|kafka:3.7.0|debezium/connect' | sort

hdr 'S2 起：一条 compose up，等 MySQL 能查、Connect 能答'
docker compose up -d
for i in $(seq 1 120); do
  alive cdc46lab-mysql-1 || die "mysql 容器没起来"
  alive cdc46lab-connect-1 || die "connect 容器没起来"
  if my -e 'SELECT 1' >/dev/null 2>&1 && [ "$(api -o /dev/null -w '%{http_code}' "$REST/connector-plugins")" = 200 ]; then break; fi
  sleep 2
done
docker ps --format '{{.Names}} {{.Image}} {{.Status}}' | grep cdc46lab
echo "MySQL 版本：$(my -N -e 'SELECT VERSION()')"
echo "Kafka 版本：$(kafka kafka-topics.sh --version)"
echo "Connect 里的 MySQL 插件：$(api $REST/connector-plugins | python3 -c 'import sys,json;print([p["class"] for p in json.load(sys.stdin) if "MySql" in p["class"]])')"

hdr 'S3 连：binlog 三项设置、建账号、建表、塞三行'
my -e "
  DROP TABLE IF EXISTS orders;
  CREATE TABLE orders (
    id BIGINT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    status VARCHAR(16) NOT NULL,
    amount DECIMAL(10,2) NOT NULL
  ) ENGINE=InnoDB;
  INSERT INTO orders VALUES (1001,7,'paid',99.00),(1002,8,'shipped',25.50),(1003,9,'created',12.00);
  CREATE USER IF NOT EXISTS 'dbz'@'%' IDENTIFIED WITH mysql_native_password BY 'dbz';
  GRANT SELECT, RELOAD, SHOW DATABASES, REPLICATION SLAVE, REPLICATION CLIENT ON *.* TO 'dbz'@'%';
  FLUSH PRIVILEGES;"
my -e "SELECT @@binlog_format AS fmt, @@binlog_row_image AS img, @@gtid_mode AS gtid, @@server_id AS sid;"
my -e "SHOW MASTER STATUS\G" | sed -n '2,6p'
echo "注册前 broker 上有几个 dbz460 开头的 topic：$(kafka kafka-topics.sh --bootstrap-server localhost:9092 --list | grep -c '^dbz460' || true)"

hdr 'S4 验一：注册 connector，初始快照把表里已有三行送出来'
register connector-orders.json shop-orders
sleep 5
echo "connector 状态：$(state shop-orders)"
echo "topic 名字：$(kafka kafka-topics.sh --bootstrap-server localhost:9092 --list | grep '\.shop\.orders$')"
echo "事件条数：$(count_topic)"
drain 0

hdr 'S5 验二：增量——同一行改两次中间态也在，删一行留墓碑'
my -e "
  INSERT INTO orders VALUES (1004,10,'created',5.00);
  UPDATE orders SET status='paid' WHERE id=1004;
  UPDATE orders SET status='cancelled' WHERE id=1004;
  DELETE FROM orders WHERE id=1003;"
sleep 6
echo "事件条数：$(count_topic)"
drain 5

hdr 'S6 验三：位点——停掉期间写两行，resume 只补这两行'
api -X PUT "$REST/connectors/shop-orders/stop" >/dev/null
sleep 3
echo "stop 后状态：$(state shop-orders)"
echo "connect_offsets 最后一条（key 是 connector 名 + 分区）："
kafka kafka-console-consumer.sh --bootstrap-server localhost:9092 --topic connect_offsets \
  --partition 0 --offset 0 --max-messages 50 --timeout-ms 15000 --property print.key=true | tail -1
my -e "UPDATE orders SET status='delivered' WHERE id=1002; INSERT INTO orders VALUES (1005,11,'created',8.00);"
n0=$(count_topic); echo "停着时写了 2 行，topic 仍是 $n0 条"
api -X PUT "$REST/connectors/shop-orders/resume" >/dev/null
wait_state shop-orders RUNNING/RUNNING
sleep 6
echo "resume 后状态：$(state shop-orders)，topic 变成 $(count_topic) 条，新增："
drain 2

hdr 'S7 失败一：数据库密码写错，POST 直接被拒（connector 根本没建上）'
python3 - <<'PY'
import json
c=json.load(open('connector-orders.json'))
c['name']='shop-badpwd'; c['config']['database.password']='wrong'
c['config']['database.server.id']='1840602'
c['config']['topic.prefix']='bad460'
json.dump(c,open('/tmp/bad.json','w'))
PY
echo -n 'POST /connectors → HTTP '
api -o /tmp/bad.out -w '%{http_code}\n' -X POST -H 'Content-Type: application/json' --data @/tmp/bad.json "$REST/connectors"
python3 -c '
import json
d=json.load(open("/tmp/bad.out"))
print("message："+d["message"].replace("\n"," "))'
echo -n '再查它的状态 → HTTP '
api -o /dev/null -w '%{http_code}\n' "$REST/connectors/shop-badpwd/status"
echo "（对比：配置合法但运行中出错的 task 会停在 RUNNING/FAILED，trace 在 status 里）"

hdr 'S8 失败二：只在 worker 上关 schema 不生效，事件自带一大段 schema'
python3 - <<'PY'
import json
c=json.load(open('connector-orders.json'))
c['name']='shop-envelope'; c['config']['topic.prefix']='env460'
c['config']['database.server.id']='1840603'
for k in ('key.converter','value.converter','key.converter.schemas.enable','value.converter.schemas.enable'):
    c['config'].pop(k,None)
json.dump(c,open('/tmp/env.json','w'))
PY
api -X POST -H 'Content-Type: application/json' --data @/tmp/env.json "$REST/connectors" >/dev/null
wait_state shop-envelope RUNNING/RUNNING
sleep 5
kafka kafka-console-consumer.sh --bootstrap-server localhost:9092 --topic env460.shop.orders \
  --partition 0 --offset 0 --max-messages 5 --timeout-ms 15000 2>/dev/null | head -1 > /tmp/env1.json
python3 - <<'PY'
import json
s=open('/tmp/env1.json').read().strip()
if not s:
    print("（没收到事件：topic 可能还没建，或消费者起晚了）")
else:
    e=json.loads(s)
    print("顶层字段："+str(sorted(e.keys())))
    print("payload 字段："+str(sorted(e["payload"].keys())))
    print("整条字节数："+str(len(json.dumps(e,ensure_ascii=False))))
PY

hdr 'S9 失败三：offsets 不能改——PUT 405、运行中 DELETE 400'
echo -n 'PUT /connectors/shop-orders/offsets → '
api -o /dev/null -w '%{http_code}\n' -X PUT "$REST/connectors/shop-orders/offsets"
echo -n '运行中 DELETE /connectors/shop-orders/offsets → '
api -o /tmp/del.out -w '%{http_code}\n' -X DELETE "$REST/connectors/shop-orders/offsets"
echo "body：$(head -c 200 /tmp/del.out)"
echo -n '先 stop 再 DELETE（换一个连接器试）→ '
api -X PUT "$REST/connectors/shop-envelope/stop" >/dev/null; sleep 3
api -o /dev/null -w '%{http_code}\n' -X DELETE "$REST/connectors/shop-envelope/offsets"
api -X DELETE "$REST/connectors/shop-envelope" >/dev/null

hdr 'S10 退：删 connector、清容器和卷'
for n in shop-orders shop-badpwd; do echo -n "DELETE $n → "; api -o /dev/null -w '%{http_code}\n' -X DELETE "$REST/connectors/$n"; done
sleep 2
docker compose down -v
echo "残留 cdc46lab 容器：$(docker ps -a --format '{{.Names}}' | grep -c cdc46lab || true)"
echo "总耗时：$(( $(date +%s) - t0 )) 秒"

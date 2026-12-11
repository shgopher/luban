#!/usr/bin/env bash
# 46.2 数据角色：主数据 / 副本 / 派生 的可运行实验包
#
#   ./run.sh up        起主库 + 从库两个容器（已存在则复用）
#   ./run.sh demo      全流程：备份 → 并发写 → 误操作 → 定位 → 影子库演练 → 恢复 → 对账
#   ./run.sh replica   用备份重建副本，再演示“副本被应用写入”会怎样
#   ./run.sh derived   派生层重算（计时）与口径变化
#   ./run.sh check     用 rolecheck 给这份数据做角色体检
#   ./run.sh purge     失败路径：binlog 被清掉之后，恢复只能退到备份点
#   ./run.sh down      停掉本脚本起的两个容器
#
# 环境：Docker + mysql:8.0（实测 8.0.46）+ 宿主机 mysql/mysqlbinlog 命令行 + Go 1.24+
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." && pwd)"
WORK="${WORK:-$ROOT/.cache/m462}"
MASTER=m462-master
REPLICA=m462-replica
NET=m462net
MPORT="${MPORT:-3406}"
RPORT="${RPORT:-3407}"
REPL_USER=repl
REPL_PASS=replpass

mkdir -p "$WORK"
log() { printf '\033[36m[46.2]\033[0m %s\n' "$*"; }
die() { printf '\033[31m[46.2] %s\033[0m\n' "$*"; exit 1; }

# 连主库 / 从库（-Nse 只出值，方便塞进 shell 变量）
mq()  { docker exec -i "$MASTER"  mysql -uroot --default-character-set=utf8mb4 "$@"; }
rq()  { docker exec -i "$REPLICA" mysql -uroot --default-character-set=utf8mb4 "$@"; }
mydump() { docker exec -i "$MASTER" mysqldump -uroot --default-character-set=utf8mb4 "$@"; }
mqN() { mq -Nse "$1"; }
rqN() { rq -Nse "$1"; }

# 主库当前的 binlog 文件与位点
cur_binlog() { mqN "SHOW MASTER STATUS" | awk '{print $1" "$2}'; }

up() {
  docker network inspect "$NET" >/dev/null 2>&1 || docker network create "$NET" >/dev/null

  if ! docker inspect "$MASTER" >/dev/null 2>&1; then
    log "启动主库 ${MASTER}（port ${MPORT}，ROW + FULL，binlog 开）"
    docker run -d --name "$MASTER" --network "$NET" -p "$MPORT:3306" \
      -e MYSQL_ALLOW_EMPTY_PASSWORD=yes mysql:8.0 \
      --server-id=1 --log-bin=/var/lib/mysql/binlog \
      --binlog-format=ROW --binlog-row-image=FULL \
      --default-authentication-plugin=mysql_native_password >/dev/null
  fi
  if ! docker inspect "$REPLICA" >/dev/null 2>&1; then
    log "启动从库 ${REPLICA}（port ${RPORT}，server-id=2）"
    docker run -d --name "$REPLICA" --network "$NET" -p "$RPORT:3306" \
      -e MYSQL_ALLOW_EMPTY_PASSWORD=yes mysql:8.0 \
      --server-id=2 --relay-log=/var/lib/mysql/relay --skip-replica-start=ON \
      --default-authentication-plugin=mysql_native_password >/dev/null
  fi

  log "等待两个实例就绪（首次初始化可能要 1~2 分钟）"
  # 注意：初始化阶段那个临时 mysqld 也会应 ping，随后被关掉重启。
  # 只 ping 一次会在“临时实例已经退出、正式实例还没起来”的缝里判定就绪，所以要求连续三次成功。
  stable=0
  for _ in $(seq 1 180); do
    if docker exec "$MASTER" mysqladmin -uroot ping >/dev/null 2>&1 \
       && docker exec "$REPLICA" mysqladmin -uroot ping >/dev/null 2>&1; then
      stable=$((stable + 1))
      if [ "$stable" -ge 3 ]; then
        log "就绪：主库 $(mqN 'SELECT VERSION()') / 从库 $(rqN 'SELECT VERSION()')"
        return 0
      fi
    else
      stable=0
    fi
    sleep 1
  done
  die "120 秒内没起来，看 docker logs $MASTER"
}

reset() {
  log "重建 shop 库（orders 200 笔 + 空的派生表 + 空账本）"
  mq -e "FLUSH BINARY LOGS" >/dev/null 2>&1 || true
  mq < "$HERE/sql/00_schema.sql"
  mq < "$HERE/sql/10_seed.sql" >/dev/null
  mq -e "INSERT INTO ops_meta.backup_ledger (taken_at, method, verified) VALUES (NOW(), 'none', 0)" 2>/dev/null || true
  mq -e "DELETE FROM ops_meta.backup_ledger"
  rq -e "SET GLOBAL super_read_only = OFF; SET GLOBAL read_only = OFF" >/dev/null 2>&1 || true
  rq -e "STOP REPLICA" >/dev/null 2>&1 || true
  rq -e "DROP DATABASE IF EXISTS shop; DROP DATABASE IF EXISTS ops_meta" || true
}

# 带位点的一致性备份：--source-data=2 把位点写成注释，导入到哪个库都安全
backup() {
  local out="$1"
  mydump --single-transaction --source-data=2 --databases shop > "$out"
  local f p
  f=$(grep -o "MASTER_LOG_FILE='[^']*'" "$out" | cut -d"'" -f2)
  p=$(grep -o "MASTER_LOG_POS=[0-9]*" "$out" | cut -d= -f2)
  echo "$f $p" > "$WORK/pitr.pos"
  log "备份完成 $(wc -c < "$out") 字节，位点 $(cat "$WORK/pitr.pos" | tr '\n' ' ')"
}

# 把备份导入指定库（rename_db 为空表示按原名导入）
restore_dump() {
  local dump="$1" target="$2" file
  file="$WORK/dump_${target}.sql"
  if [ -n "$target" ] && [ "$target" != "shop" ]; then
    sed -E "s/^(CREATE DATABASE .*)\`shop\`/\1\`${target}\`/; s/^USE \`shop\`;/USE \`${target}\`;/" \
      "$dump" > "$file"
  else
    cp "$dump" "$file"
  fi
  mq -e "DROP DATABASE IF EXISTS \`${target}\`" 2>/dev/null || true
  mq < "$file" >/dev/null
}

# 回放 binlog 的一段到目标库：[start,stop)
replay() {
  local file="$1" start="$2" stop="$3" target="$4" out
  out="$WORK/replay_${target}_${start}_${stop}.sql"
  mysqlbinlog --start-position="$start" --stop-position="$stop" "$WORK/$file" > "$out"
  if [ "$target" != "shop" ]; then
    # ROW 事件里带着表名，靠 --rewrite-db 把事件改投到影子库
    mysqlbinlog --rewrite-db="shop->${target}" --start-position="$start" --stop-position="$stop" \
      "$WORK/$file" > "$out"
  fi
  mq < "$out" >/dev/null
  log "回放 [$start, $stop) 完成：$(wc -l < "$out") 行 SQL"
}

# 在 binlog 里定位“误操作那笔事务”的起点：往前找最近的 BEGIN
locate_bad_txn() {
  local file="$1" from="$2"
  docker cp "$MASTER:/var/lib/mysql/$file" "$WORK/$file" >/dev/null
  mysqlbinlog --base64-output=decode-rows -v --start-position="$from" \
    "$WORK/$file" > "$WORK/scan.txt"
  awk '/^# at /{at=$3} /^BEGIN$/{begin=at} /### UPDATE `shop`\.`orders`/{print begin; exit}' \
    "$WORK/scan.txt"
}

ledger_add() { # $1=file $2=pos $3=size $4=verified
  mq -e "INSERT INTO ops_meta.backup_ledger (taken_at, method, binlog_file, binlog_pos, size_bytes, verified)
         VALUES (NOW(), 'mysqldump --single-transaction --source-data=2', '$1', $2, $3, $4)"
}

# ---------------------------------------------------------------- 主实验
incident() {
  reset
  local f p
  set -- $(cur_binlog); f=$1; p=$2
  log "=== 第 1 步：一致性备份（此刻位点 $f:${p}） ==="
  backup "$WORK/dump.sql"
  f=$(awk 'NR==1{print $1}' "$WORK/pitr.pos"); p=$(awk 'NR==1{print $2}' "$WORK/pitr.pos")

  log "=== 第 2 步：备份期间业务没停——写入 5 笔新订单 ==="
  mq -e "INSERT INTO shop.orders (id,user_id,status,amount,created_at) VALUES
    (3001,2001,2,199.00,'2026-12-06 09:10:00'),
    (3002,2002,1, 89.90,'2026-12-06 09:20:00'),
    (3003,2003,2, 49.50,'2026-12-06 09:30:00'),
    (3004,2004,9, 15.00,'2026-12-06 09:40:00'),
    (3005,2005,2,299.00,'2026-12-06 09:50:00')"
  mq -e "SELECT COUNT(*) AS rows_cnt, SUM(amount) AS amt FROM shop.orders" | tee "$WORK/before.txt"
  # 这里把“备份做完之后现取的位点”存下来——失败路径 A 就靠它，它是错的
  cur_binlog > "$WORK/late.pos"

  log "=== 第 3 步：误操作——补贴回滚脚本 WHERE 少写一层，180 笔被清零 ==="
  mq -e "UPDATE shop.orders SET amount = 0 WHERE id <= 180"
  mq -e "SELECT COUNT(*) AS rows_cnt, SUM(amount) AS amt FROM shop.orders" | tee "$WORK/after.txt"

  log "=== 第 4 步：在 binlog 里找出这笔事务从哪开始 ==="
  set -- $(cur_binlog)
  local bad
  bad=$(locate_bad_txn "$1" "$p")
  echo "$1 $bad" > "$WORK/bad.pos"
  log "误操作事务起点 stop-position=${bad}；备份位点 start-position=$p"
  grep -m1 -n "### UPDATE \`shop\`.\`orders\`" "$WORK/scan.txt" || true

  log "=== 第 5 步：影子库演练（先在 shop_dry 上把恢复脚本跑一遍）==="
  restore_dump "$WORK/dump.sql" shop_dry
  mq -e "SELECT '导入备份后' AS stage, COUNT(*) AS rows_cnt, SUM(amount) AS amt FROM shop_dry.orders"
  replay "$f" "$p" "$bad" shop_dry
  mq -e "SELECT '回放增量后' AS stage, COUNT(*) AS rows_cnt, SUM(amount) AS amt FROM shop_dry.orders"
  log "对账：影子库的数字 = 误操作前的数字，才允许动生产"
  ledger_add "$f" "$p" "$(wc -c < "$WORK/dump.sql")" 1

  log "=== 第 6 步：真恢复（drop + 导入 + 回放到误操作前） ==="
  mq -e "DROP DATABASE IF EXISTS shop"
  restore_dump "$WORK/dump.sql" shop
  replay "$f" "$p" "$bad" shop
  mq -e "SELECT COUNT(*) AS rows_cnt, SUM(amount) AS amt,
                 SUM(CASE WHEN status=2 THEN amount ELSE 0 END) AS amt_paid,
                 SUM(CASE WHEN status=9 THEN 1 ELSE 0 END) AS cnt_canceled
            FROM shop.orders" | tee "$WORK/recovered.txt"

  log "=== 第 7 步：把派生层也重建一遍（它是派生，不许从备份恢复）==="
  mq < "$HERE/sql/20_dws_build.sql"
  mq < "$HERE/sql/30_reconcile.sql"
}

# ---------------------------------------------------------------- 失败路径 A：位点取错
wrong_position() {
  log "=== 失败路径 A：位点不是从备份文件里取的，而是备份“做完之后”现取的 ==="
  local f dump_pos late bad
  f=$(awk 'NR==1{print $1}' "$WORK/pitr.pos")
  dump_pos=$(awk 'NR==1{print $2}' "$WORK/pitr.pos")
  late=$(awk '{print $2}' "$WORK/late.pos")
  bad=$(awk '{print $2}' "$WORK/bad.pos")
  log "备份文件里记的位点：$f:$dump_pos"
  log "现取的位点（备份做完之后）：$f:$late  —— 中间隔着 5 笔正常写入"
  restore_dump "$WORK/dump.sql" shop_wrong
  replay "$f" "$late" "$bad" shop_wrong
  mq -e "SELECT '用晚到的位点恢复' AS stage, COUNT(*) AS rows_cnt, SUM(amount) AS amt FROM shop_wrong.orders"
  mq -e "SELECT '误操作前应该是'   AS stage, COUNT(*) AS rows_cnt, SUM(amount) AS amt FROM shop_dry.orders"
  log "两次数字的差，就是“备份内容”和“位点”不同源漏掉的那几笔——恢复看起来成功了，账却是缺的"
}

# ---------------------------------------------------------------- 失败路径 B：binlog 被清
purge_binlog() {
  log "=== 失败路径 B：binlog 按保留期被 purge 掉，恢复和副本一起断 ==="
  reset
  mq < "$HERE/sql/20_dws_build.sql" >/dev/null
  backup "$WORK/dump_purge.sql" >/dev/null
  local f p
  f=$(awk 'NR==1{print $1}' "$WORK/pitr.pos"); p=$(awk 'NR==1{print $2}' "$WORK/pitr.pos")
  build_replica >/dev/null
  log "备份位点记录下来：$f:${p}；副本也按这个位点接上了"

  mq -e "CREATE USER IF NOT EXISTS 'binlog'@'%' IDENTIFIED WITH caching_sha2_password BY 'binlogpass';
         GRANT REPLICATION SLAVE, REPLICATION CLIENT ON *.* TO 'binlog'@'%'"
  mq -e "FLUSH BINARY LOGS"
  local next
  next=$(mqN "SHOW MASTER STATUS" | awk '{print $1}')
  mq -e "PURGE BINARY LOGS TO '$next'"
  log "已 purge 到 ${next}：位点 $f:$p 所在的文件没了"

  log "--- 客户端想回放这段增量 ---"
  set +e
  out=$(mysqlbinlog --read-from-remote-server --host=127.0.0.1 --port="$MPORT" \
        -ubinlog -pbinlogpass --start-position="$p" "$f" 2>&1 >/dev/null | grep -v Warning)
  set -e
  printf '  %s\n' "$out"

  log "--- 副本断线久了，还想从旧位点续上 ---"
  rq -e "STOP REPLICA"
  rq -e "CHANGE REPLICATION SOURCE TO SOURCE_LOG_FILE='$f', SOURCE_LOG_POS=$p"
  rq -e "START REPLICA"
  sleep 2
  rq -e "SHOW REPLICA STATUS\G" | grep -E "Replica_IO_Running:|Replica_SQL_Running:|Last_IO_Error:"
  log "结论：1236 = 服务端不再保留那段历史；副本只能整份重建，主数据只能退到备份那一刻"
}

# ---------------------------------------------------------------- 副本
# 副本的“只读”要分两个账号看：普通账号会被 read_only 挡住，SUPER 账号不会。
# 这条差别是“副本被应用写入”最常见的成因——你开了 read_only，但应用账号权限太大。
app_sql() { docker exec -i -e MYSQL_PWD=apppass "$REPLICA" mysql -uapp --default-character-set=utf8mb4 "$@"; }

# 用“备份 + 位点”把从库建起来：这就是“副本可重建”的全部内容
build_replica() {
  local f p
  mq -e "CREATE USER IF NOT EXISTS '$REPL_USER'@'%' IDENTIFIED WITH mysql_native_password BY '$REPL_PASS';
         GRANT REPLICATION SLAVE ON *.* TO '$REPL_USER'@'%'" >/dev/null
  mydump --single-transaction --source-data=2 --databases shop > "$WORK/dump_replica.sql"
  f=$(grep -o "MASTER_LOG_FILE='[^']*'" "$WORK/dump_replica.sql" | cut -d"'" -f2)
  p=$(grep -o "MASTER_LOG_POS=[0-9]*" "$WORK/dump_replica.sql" | cut -d= -f2)
  rq -e "STOP REPLICA" >/dev/null 2>&1 || true
  rq -e "DROP DATABASE IF EXISTS shop; DROP DATABASE IF EXISTS ops_meta"
  rq < "$WORK/dump_replica.sql" >/dev/null
  rq -e "CHANGE REPLICATION SOURCE TO SOURCE_HOST='$MASTER', SOURCE_PORT=3306,
         SOURCE_USER='$REPL_USER', SOURCE_PASSWORD='$REPL_PASS',
         SOURCE_LOG_FILE='$f', SOURCE_LOG_POS=$p, GET_SOURCE_PUBLIC_KEY=1"
  rq -e "START REPLICA"
  rq -e "CREATE USER IF NOT EXISTS 'app'@'%' IDENTIFIED WITH mysql_native_password BY 'apppass';
         GRANT SELECT, INSERT, UPDATE, DELETE ON shop.* TO 'app'@'%'" >/dev/null
  # 建好就把只读打开：副本从第一天起就只能被主库写
  rq -e "SET GLOBAL read_only = ON; SET GLOBAL super_read_only = ON"
  sleep 2
  log "副本已按 $f:$p 接上，只读开关已打开"
}

replica() {
  reset
  mq < "$HERE/sql/20_dws_build.sql"     # 派生层也建出来，副本才有东西对账
  log "=== 副本 1：用同一套“备份 + 位点”把从库建起来 ==="
  build_replica
  rq -e "SHOW REPLICA STATUS\G" | grep -E "Replica_IO_Running:|Replica_SQL_Running:|Seconds_Behind_Source:|Exec_Source_Log_Pos"

  log "=== 副本 2：主库写一笔，副本 1 秒后就有 ==="
  mq -e "INSERT INTO shop.orders (id,user_id,status,amount,created_at) VALUES (4001,3001,2,520.00,'2026-12-06 18:00:00')"
  sleep 1
  rq -e "SELECT '副本读到' AS who, id, amount FROM shop.orders WHERE id=4001"

  log "=== 副本 3：有人临时关掉只读去修数据，然后忘了开回来 ==="
  rq -e "SET GLOBAL super_read_only = OFF; SET GLOBAL read_only = OFF"
  log "副本现在的只读状态：read_only=$(rqN 'SELECT @@read_only') super_read_only=$(rqN 'SELECT @@super_read_only')"
  app_sql -e "INSERT INTO shop.orders (id,user_id,status,amount,created_at) VALUES (4002,9999,9,1.00,'2026-12-06 19:00:00')" 2>&1 | sed 's/^/  app 写入：/' || true
  log "上面没有报错，就是写进去了——副本此刻已经不是镜像"
  mq -e "INSERT INTO shop.orders (id,user_id,status,amount,created_at) VALUES (4002,3002,2,88.00,'2026-12-06 19:10:00')"
  sleep 2
  rq -e "SHOW REPLICA STATUS\G" | grep -E "Replica_SQL_Running:|Seconds_Behind_Source:"
  rqN "SELECT LAST_ERROR_NUMBER, LAST_ERROR_MESSAGE FROM performance_schema.replication_applier_status_by_worker WHERE LAST_ERROR_NUMBER <> 0"

  log "=== 副本 4：修复——删分叉行、把只读开回去、重启复制线程 ==="
  rq -e "DELETE FROM shop.orders WHERE id=4002; SET GLOBAL read_only=ON; START REPLICA"
  sleep 2
  rq -e "SHOW REPLICA STATUS\G" | grep -E "Replica_SQL_Running:|Seconds_Behind_Source:|Last_Error:"
  rq -e "SELECT '修复后' AS who, id, amount FROM shop.orders WHERE id=4002"

  log "=== 副本 5：read_only 挡住了谁、没挡住谁 ==="
  app_sql -e "INSERT INTO shop.orders (id,user_id,status,amount,created_at) VALUES (4003,9999,9,1.00,'2026-12-06 20:00:00')" 2>&1 | sed 's/^/  app  写入：/' || true
  rq -e "INSERT INTO shop.orders (id,user_id,status,amount,created_at) VALUES (4004,9999,9,1.00,'2026-12-06 20:10:00')" 2>&1 | sed 's/^/  root 写入：/' || true
  rq -e "SELECT '副本上多出来的本地行' AS note, id FROM shop.orders WHERE id IN (4003,4004)"
  log "root 写进来了：read_only 挡的是普通账号，SUPER 绕过它——应用账号权限开太大，只读等于没开"
  rq -e "SET GLOBAL super_read_only = ON"
  rq -e "INSERT INTO shop.orders (id,user_id,status,amount,created_at) VALUES (4005,9999,9,1.00,'2026-12-06 20:20:00')" 2>&1 | sed 's/^/  root 写入：/' || true
  log "super_read_only=ON 之后连 root 也写不进来；生产副本两个都要开"
  rq -e "SET GLOBAL super_read_only = OFF; DELETE FROM shop.orders WHERE id IN (4003,4004);
         SET GLOBAL read_only = ON; SET GLOBAL super_read_only = ON" 2>/dev/null || true
}

# ---------------------------------------------------------------- 派生
derived() {
  reset
  log "=== 派生 1：整表重算，计时（同一份主数据，从头算一遍）==="
  local t0 t1
  t0=$(python3 -c 'import time;print(time.time())')
  mq < "$HERE/sql/20_dws_build.sql"
  t1=$(python3 -c 'import time;print(time.time())')
  python3 -c "print('  重算耗时 %.1f ms' % (($t1-$t0)*1000))"
  mq -e "SELECT COUNT(*) AS dws_rows, MIN(d) AS from_day, MAX(d) AS to_day, MAX(built_at) AS built_at FROM shop.dws_order_daily"
  mq < "$HERE/sql/30_reconcile.sql"

  log "=== 派生 2：口径变了，同一个 DROP + INSERT SELECT 算出来的数就变了 ==="
  mq -e "SELECT 'v1：GMV 只算已支付' AS caliber, SUM(orders_cnt) AS orders_cnt, SUM(paid_amt) AS gmv FROM shop.dws_order_daily"
  t0=$(python3 -c 'import time;print(time.time())')
  mq < "$HERE/sql/21_dws_build_v2.sql"
  t1=$(python3 -c 'import time;print(time.time())')
  python3 -c "print('  重算耗时 %.1f ms' % (($t1-$t0)*1000))"
  mq -e "SELECT 'v2：GMV 含取消单' AS caliber, SUM(orders_cnt) AS orders_cnt, SUM(paid_amt) AS gmv FROM shop.dws_order_daily"
  log "主数据一行都没改，数字却从 14073.00 变成 42599.00——重算得到的不是“同一份数据”，是“同一份数据 + 新口径”"

  log "=== 派生 3：派生表被业务直接写了，重算一次就把它抹掉 ==="
  mq -e "UPDATE shop.dws_order_daily SET paid_amt = 999999.00 WHERE d = (SELECT d FROM (SELECT MIN(d) d FROM shop.dws_order_daily) t)"
  mq -e "SELECT '被人手改过' AS stage, d, paid_amt FROM shop.dws_order_daily ORDER BY d LIMIT 1"
  mq < "$HERE/sql/20_dws_build.sql"
  mq -e "SELECT '重算之后' AS stage, d, paid_amt FROM shop.dws_order_daily ORDER BY d LIMIT 1"
  log "派生层的写入没有任何意义：下一次重算就没了，谁写谁负责"
}

# ---------------------------------------------------------------- 体检
run_check() {
  ( cd "$HERE/rolecheck" && GOFLAGS=-mod=mod GOPROXY=off go build -o "$WORK/rolecheck" . )
  local rc=0
  log "主库视角（port ${MPORT}）"
  set +e
  "$WORK/rolecheck" -dsn "root:@tcp(127.0.0.1:$MPORT)/shop?parseTime=true"
  rc=$?
  set -e
  log "副本视角（port ${RPORT}）"
  set +e
  "$WORK/rolecheck" -dsn "root:@tcp(127.0.0.1:$RPORT)/shop?parseTime=true"
  set -e
  log "rolecheck 退出码 ${rc}（1 = 有硬失败，可直接接监控）"
}

# 体检要有东西可查：主数据 + 派生 + 一次演练通过的备份 + 一个只读副本
prepare_healthy() {
  local f p
  reset
  mq < "$HERE/sql/20_dws_build.sql" >/dev/null
  backup "$WORK/dump_check.sql"
  f=$(awk 'NR==1{print $1}' "$WORK/pitr.pos"); p=$(awk 'NR==1{print $2}' "$WORK/pitr.pos")
  ledger_add "$f" "$p" "$(wc -c < "$WORK/dump_check.sql")" 1
  build_replica >/dev/null
}

check() {
  log "=== 角色体检：健康状态 ==="
  prepare_healthy
  run_check
}

drift() {
  log "=== 配置漂移：有人把 binlog_format 改成了 MIXED ==="
  prepare_healthy
  mq -e "SET GLOBAL binlog_format = 'MIXED'"
  run_check
  mq -e "SET GLOBAL binlog_format = 'ROW'"
  log "已改回 ROW；体检只认“现在的配置”，不认“设计文档里写的”"
}

down() {
  docker rm -f "$MASTER" "$REPLICA" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
  log "已停掉两个容器"
}

case "${1:-demo}" in
  up) up ;;
  demo) up; incident ;;
  replica) up; replica ;;
  derived) up; derived ;;
  check) up; check ;;
  drift) up; drift ;;
  purge) up; purge_binlog ;;
  wrong-pos) up; wrong_position ;;
  down) down ;;
  *) echo "用法：$0 {up|demo|replica|derived|check|drift|purge|wrong-pos|down}"; exit 1 ;;
esac

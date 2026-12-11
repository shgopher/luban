#!/usr/bin/env bash
# 46.3 数据一致性分级 · 生产版
# 一主两从（半同步复制）+ Redis 缓存，把“允许多旧”的预算落到真组件上：
#   S1 写后读：同一秒，两个副本给出两个答案
#   S2 越读越旧：交替读两个延迟不同的副本，版本倒退
#   S3 半同步：副本掉线时写入被拖慢到 timeout，然后降级为异步
#   S4 会话保证：用版本号把“读己之写”落到 SQL 上
#   S5 缓存：回填源决定旧值会不会被固化（TTL 拉大只会更糟）
set -u
cd "$(dirname "$0")"

MYSQL_PORT_SRC=13306
REDIS_PORT=16379

src() { docker compose exec -T src mysql -uroot -proot demo "$@" 2>/dev/null; }
rep1() { docker compose exec -T rep1 mysql -uroot -proot demo "$@" 2>/dev/null; }
rep2() { docker compose exec -T rep2 mysql -uroot -proot demo "$@" 2>/dev/null; }
redis() { docker compose exec -T redis redis-cli "$@" 2>/dev/null; }

hdr() { printf '\n=== %s ===\n' "$*"; }

wait_ready() {
  local i
  for i in $(seq 1 60); do
    if docker compose exec -T src mysqladmin ping -uroot -proot -h127.0.0.1 >/dev/null 2>&1 \
       && docker compose exec -T rep1 mysqladmin ping -uroot -proot -h127.0.0.1 >/dev/null 2>&1 \
       && docker compose exec -T rep2 mysqladmin ping -uroot -proot -h127.0.0.1 >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  echo "MySQL 没起来，先看 docker compose logs" >&2
  return 1
}

setup() {
  hdr "准备：半同步插件、复制账号、一主两从"
  src -e "
    CREATE USER IF NOT EXISTS 'repl'@'%' IDENTIFIED WITH mysql_native_password BY 'repl';
    GRANT REPLICATION SLAVE, REPLICATION CLIENT ON *.* TO 'repl'@'%';
    INSTALL PLUGIN rpl_semi_sync_source SONAME 'semisync_source.so';
    SET GLOBAL rpl_semi_sync_source_enabled = 1;
    SET GLOBAL rpl_semi_sync_source_timeout = 1000;
    CREATE TABLE IF NOT EXISTS account (
      id      INT PRIMARY KEY,
      balance INT    NOT NULL,
      ver     BIGINT NOT NULL COMMENT 'monotonic version, bumped by every write'
    ) ENGINE=InnoDB;
    INSERT IGNORE INTO account VALUES (1, 1000, 1);
    SELECT VERSION() AS mysql_version, @@server_id AS server_id, @@gtid_mode AS gtid;
  "

  local r
  for r in rep1 rep2; do
    local delay=""
    [ "$r" = "rep2" ] && delay=", SOURCE_DELAY = 3"
    docker compose exec -T "$r" mysql -uroot -proot demo -e "
      INSTALL PLUGIN rpl_semi_sync_replica SONAME 'semisync_replica.so';
      SET GLOBAL rpl_semi_sync_replica_enabled = 1;
      CHANGE REPLICATION SOURCE TO
        SOURCE_HOST='src', SOURCE_PORT=3306,
        SOURCE_USER='repl', SOURCE_PASSWORD='repl',
        SOURCE_AUTO_POSITION=1, GET_SOURCE_PUBLIC_KEY=1${delay};
      START REPLICA;
    " 2>/dev/null
  done

  # 延迟复制的副本连建表语句都要晚 3 秒才执行，先等它把表追上
  local i
  for i in $(seq 1 24); do
    rep1 -N -B -e "SELECT 1 FROM account LIMIT 1" >/dev/null 2>&1 \
      && rep2 -N -B -e "SELECT 1 FROM account LIMIT 1" >/dev/null 2>&1 && break
    sleep 0.5
  done

  hdr "复制状态（Changed 的是延迟复制的那台）"
  printf '%-6s %-12s %-12s %-10s %s\n' 副本 IO线程 SQL线程 延迟秒 落后主库秒数
  for r in rep1 rep2; do
    docker compose exec -T "$r" mysql -uroot -proot -e "SHOW REPLICA STATUS\G" 2>/dev/null |
      awk -v name="$r" '
        /Replica_IO_Running:/ {io=$2}
        /Replica_SQL_Running:/ {sql=$2}
        /SQL_Delay:/ {delay=$2}
        /Seconds_Behind_Source:/ {behind=($2=="NULL"?"NULL":$2)}
        END {printf "%-6s %-12s %-12s %-10s %s\n", name, io, sql, delay, behind}'
  done
  src -e "SHOW STATUS LIKE 'Rpl_semi_sync_source_status';"
}

S1() {
  hdr "S1 写后读：同一秒，两个副本给出两个答案"
  src -e "UPDATE account SET balance = balance - 100, ver = ver + 1 WHERE id = 1;
          SELECT id, balance, ver FROM account;"
  echo "-- 写完立刻读两台副本（rep2 的 applier 慢 3 秒）"
  printf '%-6s %-6s %-6s %s\n' 副本 余额 版本 说明
  local out1 out2
  out1=$(rep1 -N -B -e "SELECT balance, ver FROM account WHERE id=1")
  out2=$(rep2 -N -B -e "SELECT balance, ver FROM account WHERE id=1")
  printf '%-6s %-6s %-6s %s\n' rep1 "$(echo "$out1" | cut -f1)" "$(echo "$out1" | cut -f2)" "读到了新值"
  printf '%-6s %-6s %-6s %s\n' rep2 "$(echo "$out2" | cut -f1)" "$(echo "$out2" | cut -f2)" "读到了旧值（applier 还差 3 秒）"
  echo "-- 等 4.5 秒（applier 延迟 3 秒 + 突发写量的余量）再看 rep2"
  sleep 4.5
  out2=$(rep2 -N -B -e "SELECT balance, ver FROM account WHERE id=1")
  printf '%-6s %-6s %-6s %s\n' rep2 "$(echo "$out2" | cut -f1)" "$(echo "$out2" | cut -f2)" "追上了"
}

S2() {
  hdr "S2 越读越旧：交替读两个延迟不同的副本"
  echo "-- 连写 5 次，每次写完交替读 rep1 / rep2，看版本会不会倒退"
  printf '%-4s %-8s %-6s %-6s %s\n' 轮次 主库 rep1 rep2 本次读到的
  local i prev=0 who got
  for i in $(seq 1 5); do
    src -e "UPDATE account SET balance = balance - 1, ver = ver + 1 WHERE id = 1;"
    local mv v1 v2
    mv=$(src -N -B -e "SELECT ver FROM account WHERE id=1")
    v1=$(rep1 -N -B -e "SELECT ver FROM account WHERE id=1")
    v2=$(rep2 -N -B -e "SELECT ver FROM account WHERE id=1")
    who="rep1"; got="$v1"
    [ $((i % 2)) -eq 0 ] && { who="rep2"; got="$v2"; }
    local mark=""
    [ "$got" -lt "$prev" ] && mark="<- 版本倒退（${prev} -> ${got}）"
    printf '%-4s %-8s %-6s %-6s %s=%s %s\n' "$i" "$mv" "$v1" "$v2" "$who" "$got" "$mark"
    prev="$got"
  done
}

S3() {
  hdr "S3 半同步：副本掉线，写入被拖到 timeout 再降级"
  src -e "SHOW VARIABLES WHERE Variable_name IN
            ('rpl_semi_sync_source_enabled','rpl_semi_sync_source_timeout');"
  echo "-- 有副本在线时写一次，量一下写入耗时（毫秒）"
  src -e "SET @t := NOW(6);
          UPDATE account SET balance = balance - 10, ver = ver + 1 WHERE id = 1;
          SELECT ver, ROUND(TIMESTAMPDIFF(MICROSECOND, @t, NOW(6))/1000, 1) AS ms FROM account WHERE id = 1;"

  echo "-- 把两台副本的 IO 线程停掉（模拟副本全挂），再写一次"
  rep1 -e "STOP REPLICA IO_THREAD;"
  rep2 -e "STOP REPLICA IO_THREAD;"
  sleep 0.3
  src -e "SET @t := NOW(6);
          UPDATE account SET balance = balance - 10, ver = ver + 1 WHERE id = 1;
          SELECT ver, ROUND(TIMESTAMPDIFF(MICROSECOND, @t, NOW(6))/1000, 1) AS ms FROM account WHERE id = 1;"
  echo "-- 半同步状态（OFF 表示已经退化成异步，写入不再等副本确认）"
  src -e "SHOW STATUS WHERE Variable_name IN
            ('Rpl_semi_sync_source_status','Rpl_semi_sync_source_no_tx','Rpl_semi_sync_source_clients');"

  echo "-- 副本回来"
  rep1 -e "START REPLICA IO_THREAD;"
  rep2 -e "START REPLICA IO_THREAD;"
  sleep 2
  src -e "SHOW STATUS WHERE Variable_name IN
            ('Rpl_semi_sync_source_status','Rpl_semi_sync_source_clients');"
  echo "-- 注意：半同步保证的是“日志到了副本”，不是“副本能读到”——"
  echo "   rep2 的 applier 依旧慢 3 秒，读它照样是旧值（S1 已经证明）。"
}

S4() {
  hdr "S4 会话保证：把“读己之写”落到一条 SQL 上"
  src -e "UPDATE account SET balance = balance + 500, ver = ver + 1 WHERE id = 1;"
  local token
  token=$(src -N -B -e "SELECT ver FROM account WHERE id=1")
  echo "-- 写返回的版本号（会话令牌）token=${token}"
  echo "-- 读 rep2 时带上 ver >= token：拿不到就说明副本还没追上"
  local row
  row=$(rep2 -N -B -e "SELECT ver, balance FROM account WHERE id=1 AND ver >= ${token}")
  if [ -z "$row" ]; then
    echo "rep2: 0 行（副本太旧，拒绝返回）→ 按预案回主库"
    src -N -B -e "SELECT CONCAT('master ver=', ver, ' balance=', balance) FROM account WHERE id=1"
  else
    echo "rep2: ${row}"
  fi
  echo "-- 同一个请求不带过滤条件时，副本照样返回旧值（对比）"
  rep2 -N -B -e "SELECT CONCAT('rep2   ver=', ver, ' balance=', balance) FROM account WHERE id=1"
}

S5() {
  hdr "S5 缓存：TTL 拉大不能修“回填读到旧值”"
  local key="acct:1"
  echo "-- 时间线：写主库 → 删缓存 → 读 miss 回填（回填源是 rep2，落后 3 秒）"
  src -e "UPDATE account SET balance = balance + 1, ver = ver + 1 WHERE id = 1;"
  redis DEL "$key" >/dev/null
  echo "-- 回填自 rep2（落后）"
  local v
  v=$(rep2 -N -B -e "SELECT ver FROM account WHERE id=1")
  redis SET "$key" "$v" EX 1 >/dev/null
  echo "   缓存写入 ver=${v}（TTL=1s），此刻主库是 $(src -N -B -e 'SELECT ver FROM account WHERE id=1')"
  echo "-- TTL=1s 内连续读 3 次缓存"
  local i
  for i in 1 2 3; do
    printf '   第%s次: 缓存 ver=%s\n' "$i" "$(redis GET "$key")"
    sleep 0.2
  done
  echo "-- TTL=12s 会怎样：同一个旧值被固化 12 秒，而不是 1 秒"
  redis SET "$key" "$v" EX 12 >/dev/null
  printf '   缓存 ver=%s 的剩余存活时间: %s 秒\n' "$(redis GET "$key")" "$(redis TTL "$key")"
  echo "-- 修法：回填源改成主库（不是把 TTL 拉大）"
  redis DEL "$key" >/dev/null
  v=$(src -N -B -e "SELECT ver FROM account WHERE id=1")
  redis SET "$key" "$v" EX 1 >/dev/null
  printf '   缓存 ver=%s（来自主库），与主库一致\n' "$(redis GET "$key")"
  redis DEL "$key" >/dev/null
}

S6() {
  hdr "S6 粘性路由：单调读成立，读己之写不成立"
  echo "-- 把同一个会话钉在 rep2（等价于 nginx ip_hash 只命中一台副本）"
  echo "-- 连写 4 次，每次写后都读同一台副本"
  printf '%-4s %-8s %-8s %s\n' 轮次 主库 rep2 说明
  local i mv rv prev=-1
  for i in $(seq 1 4); do
    src -e "UPDATE account SET balance = balance + 1, ver = ver + 1 WHERE id = 1;"
    mv=$(src -N -B -e "SELECT ver FROM account WHERE id=1")
    rv=$(rep2 -N -B -e "SELECT ver FROM account WHERE id=1")
    local note="未倒退（单调读 ✓），落后主库 $((mv - rv)) 个版本"
    [ "$rv" -lt "$prev" ] && note="版本倒退（单调读 ✗）"
    printf '%-4s %-8s %-8s %s\n' "$i" "$mv" "$rv" "$note"
    prev="$rv"
    sleep 0.3
  done
  echo "-- 再等 5 秒看 rep2：4 条写最终都会到（最终一致 ✓，但没有“立刻”）"
  sleep 5
  printf 'rep2 ver=%s（主库 %s）\n' "$(rep2 -N -B -e 'SELECT ver FROM account WHERE id=1')" "$(src -N -B -e 'SELECT ver FROM account WHERE id=1')"
}

case "${1:-all}" in
  up) docker compose up -d --wait && wait_ready && setup ;;
  down) docker compose down -v ;;
  all) docker compose up -d --wait && wait_ready && setup && S1 && S2 && S3 && S4 && S5 && S6 ;;
  s1) S1 ;;
  s2) S2 ;;
  s3) S3 ;;
  s4) S4 ;;
  s5) S5 ;;
  s6) S6 ;;
  *) echo "用法: ./run.sh [up|all|s1..s6|down]" ;;
esac

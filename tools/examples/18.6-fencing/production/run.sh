#!/bin/bash
# 生产版：真实 MySQL 8.0.46 存储层里的 fencing 校验。
# 三个场景同一组时间线：旧主 token=1 写 t=1..13，新主 token=2 从 t=11 写。
# 用法：MYSQL_PORT=13311 MYSQL_PW='...' bash run.sh
set -euo pipefail

H=${MYSQL_HOST:-127.0.0.1}
P=${MYSQL_PORT:-13311}
PW=${MYSQL_PW:-Luban186Fence!}
DB=luban186

Q() { mysql --protocol=TCP -h"$H" -P"$P" -uroot -p"$PW" -N -B "$DB" -e "$1" 2>/dev/null; }
ADMIN() { mysql --protocol=TCP -h"$H" -P"$P" -uroot -p"$PW" -N -B -e "$1" 2>/dev/null; }

ADMIN "CREATE DATABASE IF NOT EXISTS $DB;"
Q "CREATE TABLE IF NOT EXISTS kv (k VARCHAR(32) PRIMARY KEY, val INT NOT NULL) ENGINE=InnoDB;"
Q "CREATE TABLE IF NOT EXISTS epoch_state (id INT PRIMARY KEY, epoch INT NOT NULL) ENGINE=InnoDB;"
Q "INSERT IGNORE INTO epoch_state VALUES (1, 1);"

reset() {
  Q "TRUNCATE TABLE kv; UPDATE epoch_state SET epoch=1;"
  local vals="" t
  for t in $(seq 1 20); do vals="${vals}('k_$t',0),"; done
  Q "INSERT INTO kv (k,val) VALUES ${vals%,};"
}
bump() { Q "UPDATE epoch_state SET epoch=2 WHERE id=1;"; }

# 旧主写：token=1，只有 epoch<=1 时被存储层接受；对照组不带 epoch 条件
old_write() {
  if [ "$2" = "1" ]; then
    Q "UPDATE kv SET val=val+100 WHERE k='$1' AND 1 >= (SELECT epoch FROM epoch_state WHERE id=1); SELECT ROW_COUNT();"
  else
    Q "UPDATE kv SET val=val+100 WHERE k='$1'; SELECT ROW_COUNT();"
  fi
}
# 新主写：token=2；fencing=0 时不带 epoch 条件（对照组）
new_write() { Q "UPDATE kv SET val=val+100 WHERE k='$1' AND 2 >= (SELECT epoch FROM epoch_state WHERE id=1);"; }
new_write_nofence() { Q "UPDATE kv SET val=val+100 WHERE k='$1';"; }

scenario() {
  local name="$1" fencing="$2" bump_at="$3"
  reset
  local a_ok=0 a_no=0 dup=0 dupkeys=""
  for t in $(seq 1 20); do
    if [ "$t" = "$bump_at" ]; then bump; fi
    if [ "$t" -ge 11 ]; then
      if [ "$fencing" = "1" ]; then new_write "k_$t"; else new_write_nofence "k_$t"; fi
    fi
    if [ "$t" -le 13 ]; then
      local n
      n=$(old_write "k_$t" "$fencing")
      if [ "$n" = "1" ]; then
        a_ok=$((a_ok+1))
        if [ "$t" -ge 11 ]; then
          dup=$((dup+1))
          dupkeys="${dupkeys}k_$t,"
        fi
      else
        a_no=$((a_no+1))
      fi
    fi
  done
  dupkeys=${dupkeys%,}
  [ -n "$dupkeys" ] || dupkeys="—"
  printf '%-30s %4s %6s %5s %6s %-18s %7s\n' "$name" 13 "$a_ok" "$a_no" "$dup" "$dupkeys" "$((dup*100)) 元"
}

echo "MySQL $(Q 'SELECT VERSION();')  /  存储层 epoch 写在 epoch_state 表，不靠客户端自觉"
printf '%-30s %4s %6s %5s %6s %-18s %7s\n' '实现' '旧主写' '被接受' '被拒' '重复写' '重复的 key' '重复入账'
scenario '无 fencing（到达即接受）' 0 11
scenario '有 fencing（先 +epoch 再提升）' 1 11
scenario '有 fencing（顺序写反：先提升）' 1 12

echo
echo '失败路径三：epoch 被误改回 1（回滚写错），旧主重新可写'
reset
bump
new_write k_14
printf '  epoch=2 时旧主写 k_14，ROW_COUNT=%s（拒）\n' "$(old_write k_14 1)"
Q 'UPDATE epoch_state SET epoch=1 WHERE id=1;'
printf '  epoch 回退到 1 后旧主写 k_14，ROW_COUNT=%s（收）\n' "$(old_write k_14 1)"
printf '  k_14 的余额变成 %s（两笔各 100 元，重复入账）\n' "$(Q "SELECT val FROM kv WHERE k='k_14';")"

echo
echo '校验：重叠窗口 = 13 - 11 + 1 = 3 秒；无 fencing 的重复写应等于 3'
echo '可退（已执行）：UPDATE epoch_state SET epoch=1; TRUNCATE TABLE kv; INSERT 20 个 key 归零'
reset
printf '  回退后：kv 行数=%s，epoch=%s（本演示表已复原，未动其他库）\n' "$(Q 'SELECT COUNT(*) FROM kv;')" "$(Q 'SELECT epoch FROM epoch_state WHERE id=1;')"

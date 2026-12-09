#!/usr/bin/env bash
# MySQL 适配验证：派生列部分唯一键、已回收号码复用、FK、CHECK。
# 用法：MYSQL_CMD="mysql -h127.0.0.1 -uroot" bash verify.sh
set -euo pipefail
cd "$(dirname "$0")"
MYSQL_CMD=${MYSQL_CMD:-mysql}

$MYSQL_CMD < schema.sql >/dev/null

# 在用手机号重复：必须被 ux_identity_live 拒绝
if $MYSQL_CMD acct -e "INSERT INTO identity (uid,type,value,verified,created_at)
  VALUES ('01H8B000000000000000000B','phone','+8613800000003',0,'2026-01-10 00:00:00');" 2>/dev/null; then
  echo "FAIL: 重复的在用手机号未被拒绝"; exit 1
fi
echo "OK: 在用手机号重复被拒"

# 已回收号码可以给下一个人：旧行投影为 NULL，不占唯一键
$MYSQL_CMD acct -e "UPDATE identity SET released_at='2025-12-02 00:00:00' WHERE value='+8613800000003';
INSERT INTO identity (uid,type,value,verified,created_at)
  VALUES ('01H8B000000000000000000B','phone','+8613800000003',0,'2026-01-12 00:00:00');"
[ "$($MYSQL_CMD -N -B acct -e "SELECT count(*) FROM identity WHERE value='+8613800000003';")" -eq 2 ] \
  || { echo "FAIL: 回收号码应可复用且保留历史行"; exit 1; }
echo "OK: 已回收手机号可复用，历史行保留"

# MySQL 不支持部分唯一索引：同一条语句应当语法报错
if $MYSQL_CMD acct -e "CREATE UNIQUE INDEX ux_partial ON identity(type,value) WHERE released_at IS NULL;" 2>/dev/null; then
  echo "FAIL: MySQL 不应接受 WHERE 形式的索引"; exit 1
fi
echo "OK: 部分唯一索引在 MySQL 上不支持（故用 live_key 派生列）"

# 外键：InnoDB 默认生效
if $MYSQL_CMD acct -e "INSERT INTO identity (uid,type,value,verified,created_at)
  VALUES ('NOPE','phone','x',0,'2026-01-12 00:00:00');" 2>/dev/null; then
  echo "FAIL: 孤儿标识未被外键拒绝"; exit 1
fi
echo "OK: 外键拒绝孤儿标识"

# CHECK：MySQL 8.0.16+ 生效
if $MYSQL_CMD acct -e "INSERT INTO account (uid,kind,status,created_at)
  VALUES ('01H8Z','robot','active','2026-01-12 00:00:00');" 2>/dev/null; then
  echo "FAIL: 非法 kind 未被 CHECK 拒绝"; exit 1
fi
echo "OK: CHECK 拒绝非法 kind"

echo "全部通过"

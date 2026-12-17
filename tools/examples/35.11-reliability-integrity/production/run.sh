#!/bin/bash
# 生产版复跑：sqlite3 3.43.2 + shasum 6.02
set -eu
DIR="${TMPDIR:-/tmp}/luban-35.11-$$"
mkdir -p "$DIR"
cd "$DIR"

sqlite3 shop.db <<'SQL'
PRAGMA page_size=4096;
CREATE TABLE orders(id INTEGER PRIMARY KEY, amount INTEGER NOT NULL, note TEXT NOT NULL);
WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM n WHERE x<500)
INSERT INTO orders SELECT x, x*100, printf('order-%04d-payload-%s', x, hex(randomblob(80))) FROM n;
SQL
sqlite3 shop.db ".backup backup.db"
shasum -a 256 backup.db > backup.sha256

echo "== 1. 备份校验：先验证再恢复 =="
shasum -a 256 -c backup.sha256

echo "== 2. 正常查询：前 3 行与总数 =="
sqlite3 shop.db "SELECT id, amount FROM orders ORDER BY id LIMIT 3;"
sqlite3 shop.db "SELECT count(*) FROM orders;"

echo "== 3. 模拟静默页损坏：把主库第 2 页开头 256 字节按位取反 =="
python3 - "$DIR/shop.db" <<'PY'
import sys
p = sys.argv[1]
with open(p, 'r+b') as f:
    f.seek(4096)
    b = f.read(256)
    f.seek(4096)
    f.write(bytes(x ^ 0xFF for x in b))
print("已将 shop.db 偏移 4096 处 256 字节按位取反")
PY

echo "== 4. 损坏后查询与完整性检查（SQLite 默认没有页校验和，靠页结构检查）=="
set +e
sqlite3 shop.db "SELECT count(*) FROM orders;" 2>&1
echo "查询退出码=$?"
sqlite3 shop.db "PRAGMA integrity_check;" 2>&1 | head -3
echo "integrity_check 管道退出码=$?"
set -e

echo "== 5. 从备份恢复并验证 =="
cp backup.db shop.db
shasum -a 256 -c backup.sha256
sqlite3 shop.db "PRAGMA integrity_check;"
sqlite3 shop.db "SELECT count(*) FROM orders;"

echo "== 6. 失败路径：备份文件被改动后，校验会先拦住 =="
cp backup.db tampered.db
printf 'x' | dd of=tampered.db bs=1 seek=4096 count=1 conv=notrunc 2>/dev/null
set +e
echo "篡改前："; shasum -a 256 -c backup.sha256 2>&1
cp tampered.db backup.db
echo "篡改后（把 tampered.db 换成 backup.db）："; shasum -a 256 -c backup.sha256 2>&1
echo "校验退出码=$?"
set -e
rm -rf "$DIR"

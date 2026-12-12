#!/usr/bin/env bash
# 续跑 run_all.sh 步骤 5-8（cd 都包在子 shell 里，不传染）
set -u
cd /root/lab44
SQLFILE() {
  docker exec -i mysql44 sh -c 'mysql -uroot -pLab44Root --table -v 2>&1' < "$1"
}

echo "== 步骤 5：清空小数据，灌 1000 用户 + 10 万订单 =="
{
  docker exec mysql44 mysql -uroot -pLab44Root \
    -e "TRUNCATE shop.users; TRUNCATE shop.orders; SELECT 'truncated';" 2>&1 || true
  (
    cd /root/lab44/seed || exit 1
    /opt/go1.27.1/bin/go mod init luban44/seed || true
    /opt/go1.27.1/bin/go mod tidy || true
    /opt/go1.27.1/bin/go run .
  )
} > /root/lab44/raw/06-seed.txt 2>&1
echo "raw/06-seed.txt done"

echo "== 步骤 6：EXPLAIN 索引前后对比 =="
SQLFILE /root/lab44/sql/03-explain.sql > /root/lab44/raw/07-explain.txt 2>&1
echo "raw/07-explain.txt done"

echo "== 步骤 7：原理版（内存 10 万行，全表扫描 vs 二分） =="
{
  (
    cd /root/lab44/principle || exit 1
    /opt/go1.27.1/bin/go mod init luban44/principle || true
    /opt/go1.27.1/bin/go run .
  )
} > /root/lab44/raw/08-principle.txt 2>&1
echo "raw/08-principle.txt done"

echo "== 步骤 8：三条失败路径 =="
{
  (
    cd /root/lab44/fail || exit 1
    bash fail.sh
  )
} > /root/lab44/raw/09-fail.txt 2>&1
echo "raw/09-fail.txt done"

echo "== raw/ 内容： =="
ls -la /root/lab44/raw/

#!/usr/bin/env bash
# 44.0 全流程实验驱动：按顺序跑完每一阶段，真实输出分别落在 raw/ 下。
# 用法：在实验机上 bash run_all.sh
# 已知会失败的命令（失败本身就是要记录的输出）都带 || true。
set -u
cd /root/lab44
mkdir -p raw

SQLFILE() {  # 以 root 身份把一个 SQL 文件喂进容器，--table 对齐输出，-v 回显语句
  docker exec -i mysql44 sh -c 'mysql -uroot -pLab44Root --table -v 2>&1' < "$1"
}

echo "== 步骤 0：清掉旧容器重建 =="
{
  docker rm -f mysql44 || true
  docker volume rm mysql44-data || true
  bash setup.sh
} > raw/01-install.txt 2>&1
echo "raw/01-install.txt done"

echo "== 步骤 1：建库建表与增删改查（小数据） =="
SQLFILE sql/01-basics.sql > raw/02-basics.txt 2>&1
echo "raw/02-basics.txt done"

echo "== 步骤 2：主键冲突（SQL 层被拒） =="
{
  docker exec mysql44 mysql -uroot -pLab44Root --table \
    -e "INSERT INTO shop.users (id, name, phone) VALUES (1, 'Again', '13800000009');" 2>&1 || true
} > raw/03-duplicate-key.txt
echo "raw/03-duplicate-key.txt done"

echo "== 步骤 3：建应用账号 + 宿主机客户端验证 =="
{
  docker exec -i mysql44 sh -c 'mysql -uroot -pLab44Root --table 2>&1' < sql/02-appuser.sql
  docker run --rm --network host mysql:8.4.6 \
    mysql -h127.0.0.1 -P3306 -ulab -pLab44mysql -e "SELECT CURRENT_USER();"
} > raw/04-appuser.txt 2>&1
echo "raw/04-appuser.txt done"

echo "== 步骤 4：GORM 增删改查演示 =="
{
  cd /root/lab44/gorm-demo || exit 1
  /opt/go1.27.1/bin/go mod init luban44/gorm-demo || true
  /opt/go1.27.1/bin/go mod tidy || true
  cat go.mod
  /opt/go1.27.1/bin/go run .
} > raw/05-gorm.txt 2>&1
echo "raw/05-gorm.txt done"

echo "== 步骤 5：清空小数据，灌 1000 用户 + 10 万订单 =="
{
  docker exec mysql44 mysql -uroot -pLab44Root \
    -e "TRUNCATE shop.users; TRUNCATE shop.orders; SELECT 'truncated';" 2>&1 || true
  cd /root/lab44/seed || exit 1
  /opt/go1.27.1/bin/go mod init luban44/seed || true
  /opt/go1.27.1/bin/go mod tidy || true
  /opt/go1.27.1/bin/go run .
} > raw/06-seed.txt 2>&1
echo "raw/06-seed.txt done"

echo "== 步骤 6：EXPLAIN 索引前后对比 =="
SQLFILE sql/03-explain.sql > raw/07-explain.txt 2>&1
echo "raw/07-explain.txt done"

echo "== 步骤 7：原理版（内存 10 万行，全表扫描 vs 二分） =="
{
  cd /root/lab44/principle || exit 1
  /opt/go1.27.1/bin/go mod init luban44/principle || true
  /opt/go1.27.1/bin/go run .
} > raw/08-principle.txt 2>&1
echo "raw/08-principle.txt done"

echo "== 步骤 8：三条失败路径 =="
{
  cd /root/lab44/fail || exit 1
  bash fail.sh
} > raw/09-fail.txt 2>&1
echo "raw/09-fail.txt done"

echo "== 全部完成，raw/ 内容： =="
ls -la raw/

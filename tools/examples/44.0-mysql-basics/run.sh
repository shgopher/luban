#!/usr/bin/env bash
# 44.0 MySQL 上手：全部实验按顺序复跑。
# 在一台有 Docker 的 Linux 机器上（约 2 GB 内存）从零到退场，一条命令：
#   bash run.sh
# 全部真实输出已留存本目录 raw/ 下；复跑的数字（耗时类）会有浮动，其余应一致。
# 依赖：docker、宿主机 mysql 客户端（apt-get install -y mysql-client-core-8.0）、
#       Go 1.27+（gorm-demo / seed / principle 三个程序）。
set -u
cd "$(dirname "$0")"
mkdir -p raw
SQLFILE() { docker exec -i mysql44 sh -c 'mysql -uroot -pLab44Root --table -v 2>&1' < "$1"; }

# ① 装 + 起 + 连 + 验（setup.sh 内含 docker pull 与首次就绪等待）
bash setup.sh > raw/01-install.txt 2>&1

# ② 交互式连接（人工步骤，需要终端；脚本环境里跳过，见 connect.sh）

# ③ 建库建表与增删改查
SQLFILE sql/01-basics.sql > raw/02-basics.txt 2>&1

# ④ 主键冲突（SQL 层被拒）
docker exec mysql44 mysql -uroot -pLab44Root --table \
  -e "INSERT INTO shop.users (id, name, phone) VALUES (1, 'Again', '13800000009');" \
  > raw/03-duplicate-key.txt 2>&1 || true

# ⑤ 应用账号 + 宿主机客户端验证
{ docker exec -i mysql44 sh -c 'mysql -uroot -pLab44Root --table 2>&1' < sql/02-appuser.sql
  mysql -h127.0.0.1 -P3306 -ulab -pLab44mysql -e "SELECT CURRENT_USER();"
} > raw/04-appuser.txt 2>&1

# ⑥ GORM 增删改查（GORM 打印它实际生成的 SQL）
( cd gorm-demo && /usr/local/go/bin/go run . ) > raw/05-gorm.txt 2>&1

# ⑦ 清空小数据，灌 1000 用户 + 10 万订单
{ docker exec mysql44 mysql -uroot -pLab44Root \
    -e "TRUNCATE shop.users; TRUNCATE shop.orders; SELECT 'truncated';" || true
  ( cd seed && /usr/local/go/bin/go run . )
} > raw/06-seed.txt 2>&1

# ⑧ EXPLAIN：索引前后对比 + 有索引也不用的例子
SQLFILE sql/03-explain.sql > raw/07-explain.txt 2>&1

# ⑨ 原理版：内存 10 万行，全表扫描 vs 二分
( cd principle && /usr/local/go/bin/go run . ) > raw/08-principle.txt 2>&1

# ⑩ 三条失败路径（三条真实报错）
( cd fail && bash fail.sh ) > raw/09-fail.txt 2>&1

# ⑪ 退场
bash teardown.sh > raw/10-teardown.txt 2>&1

echo "done, raw/:"; ls -la raw/

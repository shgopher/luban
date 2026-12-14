#!/usr/bin/env bash
# 18.1 生产版：MySQL 8.0.46 单主一从 + 双主冲突。只在本机 Docker 建容器/网络，不删远程任何东西。
set -euo pipefail
RP=lab181pw          # 仅实验容器口令，不是任何真实账号
IMG=mysql:8.0.46
SCHEMA='id INT AUTO_INCREMENT PRIMARY KEY, v VARCHAR(32), updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP'

q() { docker exec "$1" mysql -uroot -p"$RP" -e "$2" 2>/dev/null; }
qn() { docker exec "$1" mysql -uroot -p"$RP" -N -e "$2" 2>/dev/null; }
ready() { for i in $(seq 1 60); do q "$1" 'SELECT 1' >/dev/null 2>&1 && return 0; sleep 1; done; echo "$1 未就绪" >&2; return 1; }

echo '===== 一、单主一从 ====='
docker network create lab181-single 2>/dev/null || true
docker run -d --name lab181-master --network lab181-single -p 13311:3306 \
  -e MYSQL_ROOT_PASSWORD="$RP" -e MYSQL_DATABASE=lab181 "$IMG" \
  --server-id=1 --log-bin=mysql-bin --binlog-format=ROW >/dev/null
docker run -d --name lab181-slave --network lab181-single -p 13312:3306 \
  -e MYSQL_ROOT_PASSWORD="$RP" -e MYSQL_DATABASE=lab181 "$IMG" \
  --server-id=2 --relay-log=relay-bin >/dev/null
ready lab181-master; ready lab181-slave

q lab181-master "CREATE TABLE lab181.price ($SCHEMA) ENGINE=InnoDB;
  INSERT INTO lab181.price(id,v) VALUES(1,'v1-from-primary');
  CREATE USER 'repl'@'%' IDENTIFIED BY 'repl181'; GRANT REPLICATION SLAVE ON *.* TO 'repl'@'%';
  CREATE USER 'app'@'%' IDENTIFIED BY 'app181'; GRANT ALL ON lab181.* TO 'app'@'%';"
MF=$(qn lab181-master 'SHOW MASTER STATUS' | awk '{print $1}')
MP=$(qn lab181-master 'SHOW MASTER STATUS' | awk '{print $2}')
echo "主库位点：$MF $MP"
q lab181-slave "CREATE TABLE lab181.price ($SCHEMA) ENGINE=InnoDB;
  INSERT INTO lab181.price(id,v) VALUES(1,'v1-from-primary');"
q lab181-master "UPDATE lab181.price SET v='v2-from-primary' WHERE id=1;"
q lab181-slave "CHANGE REPLICATION SOURCE TO SOURCE_HOST='lab181-master', SOURCE_USER='repl', SOURCE_PASSWORD='repl181', SOURCE_LOG_FILE='$MF', SOURCE_LOG_POS=$MP, GET_SOURCE_PUBLIC_KEY=1;
  START REPLICA; SET GLOBAL read_only=ON;"
sleep 2
echo '从库追平：'; q lab181-slave "SELECT 'replica' AS who, v FROM lab181.price WHERE id=1;"

echo '失败路径 1：从库停复制，主库写 v3'
q lab181-slave 'STOP REPLICA'
q lab181-master "UPDATE lab181.price SET v='v3-from-primary' WHERE id=1; SELECT 'master' AS who, v FROM lab181.price WHERE id=1;"
echo '从库仍读旧值：'; q lab181-slave "SELECT 'replica' AS who, v FROM lab181.price WHERE id=1;"
q lab181-slave 'START REPLICA'; sleep 2
echo '追平后：'; q lab181-slave "SELECT 'replica' AS who, v FROM lab181.price WHERE id=1;"

echo '失败路径 2：应用账号直写从库'
docker exec lab181-slave mysql -uapp -papp181 -e "UPDATE lab181.price SET v='hacker' WHERE id=1;" 2>&1 | grep -v Warning || true

echo '===== 二、双主（每个地域都能写） ====='
docker network create lab181-multi 2>/dev/null || true
docker run -d --name lab181-dc1 --network lab181-multi -p 13313:3306 \
  -e MYSQL_ROOT_PASSWORD="$RP" -e MYSQL_DATABASE=lab181 "$IMG" \
  --server-id=11 --log-bin=mysql-bin --binlog-format=ROW \
  --auto-increment-increment=2 --auto-increment-offset=1 >/dev/null
docker run -d --name lab181-dc2 --network lab181-multi -p 13314:3306 \
  -e MYSQL_ROOT_PASSWORD="$RP" -e MYSQL_DATABASE=lab181 "$IMG" \
  --server-id=12 --log-bin=mysql-bin --binlog-format=ROW \
  --auto-increment-increment=2 --auto-increment-offset=2 >/dev/null
ready lab181-dc1; ready lab181-dc2
for c in lab181-dc1 lab181-dc2; do
  q "$c" "CREATE TABLE lab181.price ($SCHEMA) ENGINE=InnoDB;
    CREATE USER IF NOT EXISTS 'repl'@'%' IDENTIFIED BY 'repl181'; GRANT REPLICATION SLAVE ON *.* TO 'repl'@'%';"
done
F1=$(qn lab181-dc1 'SHOW MASTER STATUS' | awk '{print $1}'); P1=$(qn lab181-dc1 'SHOW MASTER STATUS' | awk '{print $2}')
F2=$(qn lab181-dc2 'SHOW MASTER STATUS' | awk '{print $1}'); P2=$(qn lab181-dc2 'SHOW MASTER STATUS' | awk '{print $2}')
echo "dc1 $F1 $P1 / dc2 $F2 $P2"
q lab181-dc2 "STOP REPLICA; CHANGE REPLICATION SOURCE TO SOURCE_HOST='lab181-dc1', SOURCE_USER='repl', SOURCE_PASSWORD='repl181', SOURCE_LOG_FILE='$F1', SOURCE_LOG_POS=$P1, GET_SOURCE_PUBLIC_KEY=1; START REPLICA;"
q lab181-dc1 "STOP REPLICA; CHANGE REPLICATION SOURCE TO SOURCE_HOST='lab181-dc2', SOURCE_USER='repl', SOURCE_PASSWORD='repl181', SOURCE_LOG_FILE='$F2', SOURCE_LOG_POS=$P2, GET_SOURCE_PUBLIC_KEY=1; START REPLICA;"
sleep 2
q lab181-dc1 "INSERT INTO lab181.price(v) VALUES('beijing-auto');"
sleep 1
q lab181-dc2 "INSERT INTO lab181.price(v) VALUES('shanghai-auto');"
sleep 2
echo '两地都看到两行（奇偶自增避免撞主键）：'
for c in lab181-dc1 lab181-dc2; do echo "--- $c"; q "$c" "SELECT id, v FROM lab181.price ORDER BY id;"; done

echo '失败路径 3：同一个 id=7 两地同时写'
q lab181-dc1 'STOP REPLICA'; q lab181-dc2 'STOP REPLICA'
q lab181-dc1 "INSERT INTO lab181.price(id,v) VALUES(7,'beijing-write');"
q lab181-dc2 "INSERT INTO lab181.price(id,v) VALUES(7,'shanghai-write');"
q lab181-dc1 'START REPLICA'; q lab181-dc2 'START REPLICA'; sleep 2
for c in lab181-dc1 lab181-dc2; do echo "--- $c 复制错误"; q "$c" "SELECT LAST_ERROR_NUMBER, LAST_ERROR_MESSAGE FROM performance_schema.replication_applier_status_by_worker WHERE LAST_ERROR_NUMBER<>0\G"; done

echo '恢复：跳过冲突事务（位点为上面报错里的 end_log_pos），业务规则选 dc1 赢'
q lab181-dc1 'STOP REPLICA'; q lab181-dc2 'STOP REPLICA'
q lab181-dc1 'CHANGE REPLICATION SOURCE TO SOURCE_LOG_POS=2134; START REPLICA;'
q lab181-dc2 'CHANGE REPLICATION SOURCE TO SOURCE_LOG_POS=2127; START REPLICA;'
q lab181-dc2 "UPDATE lab181.price SET v='beijing-write' WHERE id=7;"; sleep 2
for c in lab181-dc1 lab181-dc2; do echo "--- $c 收敛结果"; q "$c" "SELECT id, v FROM lab181.price ORDER BY id;"; done

echo '可退：dc2 退回只读单机'
q lab181-dc2 'STOP REPLICA; RESET REPLICA ALL; SET GLOBAL super_read_only=ON;'
q lab181-dc2 'SELECT @@super_read_only AS super_read_only;'
echo '完成。清理本端实验容器（可选）：docker rm -f lab181-master lab181-slave lab181-dc1 lab181-dc2'

#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
PASS='LubanPass123!'
SQL() { local n=$1; shift; docker exec -e MYSQL_PWD="$PASS" "$n" mysql -uroot -N "$@"; }
CONF_COMMON="SET GLOBAL group_replication_group_name='aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee';
SET GLOBAL group_replication_start_on_boot=OFF;
SET GLOBAL group_replication_group_seeds='mgr1:33061,mgr2:33061,mgr3:33061';
SET GLOBAL group_replication_ip_allowlist='172.16.0.0/12,127.0.0.1/8';
SET GLOBAL group_replication_member_expel_timeout=5;
CHANGE REPLICATION SOURCE TO SOURCE_USER='root', SOURCE_PASSWORD='LubanPass123!' FOR CHANNEL 'group_replication_recovery';
SET GLOBAL group_replication_recovery_get_public_key=ON;
SET GLOBAL group_replication_recovery_use_ssl=OFF;"

echo "=== 1. 三节点安装插件、写入 MGR 配置并清空初始化 GTID ==="
for i in 1 2 3; do
  SQL mgr$i -e "INSTALL PLUGIN group_replication SONAME 'group_replication.so';
  $CONF_COMMON
  SET GLOBAL group_replication_local_address='mgr$i:33061';
  RESET MASTER;"
  echo "mgr$i configured"
done

echo "=== 2. 引导 mgr1，再加入 mgr2/mgr3 ==="
SQL mgr1 -e "SET GLOBAL group_replication_bootstrap_group=ON; START GROUP_REPLICATION; SET GLOBAL group_replication_bootstrap_group=OFF;"
sleep 3
for i in 2 3; do SQL mgr$i -e "START GROUP_REPLICATION;"; done
for t in $(seq 1 60); do
  n=$(SQL mgr1 -e "SELECT COUNT(*) FROM performance_schema.replication_group_members WHERE MEMBER_STATE='ONLINE';" 2>/dev/null || echo 0)
  [ "$n" = "3" ] && break
  sleep 2
done
for i in 1 2 3; do
  echo "--- mgr$i members ---"
  SQL mgr$i -e "SELECT MEMBER_HOST, MEMBER_PORT, MEMBER_STATE, MEMBER_ROLE FROM performance_schema.replication_group_members;"
done

echo "=== 3. 主节点写入，从节点只读复制 ==="
SQL mgr1 -e "CREATE TABLE shop.t (id INT PRIMARY KEY, v VARCHAR(20)) ENGINE=InnoDB;
INSERT INTO shop.t VALUES (1,'a'),(2,'b'); SELECT * FROM shop.t ORDER BY id;"
sleep 1
for i in 2 3; do
  echo "--- mgr$i ---"
  SQL mgr$i -e "SELECT @@super_read_only, COUNT(*) FROM shop.t;" 2>&1
done
echo "--- mgr2 写（预期被 super_read_only 拒绝） ---"
SQL mgr2 -e "INSERT INTO shop.t VALUES (99,'x');" 2>&1 || true

echo "=== 4. 杀掉主节点 mgr1，观察选主 ==="
docker kill mgr1 >/dev/null
for t in $(seq 1 30); do
  NEWPRIM=$(for i in 2 3; do
    h=$(SQL mgr$i -e "SELECT MEMBER_HOST FROM performance_schema.replication_group_members WHERE MEMBER_ROLE='PRIMARY';" 2>/dev/null || true)
    if [ "$h" = "mgr$i" ]; then echo "mgr$i"; fi
  done | head -1)
  [ -n "$NEWPRIM" ] && break
  sleep 2
done
echo "elect new primary after ~$((t*2))s"
for i in 2 3; do
  echo "--- mgr$i members ---"
  SQL mgr$i -e "SELECT MEMBER_HOST, MEMBER_PORT, MEMBER_STATE, MEMBER_ROLE FROM performance_schema.replication_group_members;"
done
echo "new primary = $NEWPRIM"
SQL "$NEWPRIM" -e "INSERT INTO shop.t VALUES (3,'after-failover'); SELECT * FROM shop.t ORDER BY id;"
sleep 1
for i in 2 3; do
  [ "mgr$i" = "$NEWPRIM" ] || { echo "--- mgr$i 读到 ---"; SQL mgr$i -e "SELECT * FROM shop.t ORDER BY id;"; }
done

echo "=== 5. 重启 mgr1 并重新加入 ==="
docker start mgr1 >/dev/null
for t in $(seq 1 40); do SQL mgr1 -e "SELECT 1" >/dev/null 2>&1 && break; sleep 1; done
SQL mgr1 -e "$CONF_COMMON
SET GLOBAL group_replication_local_address='mgr1:33061';
START GROUP_REPLICATION;"
for t in $(seq 1 60); do
  st=$(SQL mgr2 -e "SELECT MEMBER_STATE FROM performance_schema.replication_group_members WHERE MEMBER_HOST='mgr1';" 2>/dev/null || echo '')
  [ "$st" = "ONLINE" ] && break
  sleep 2
done
echo "--- mgr2 看到的成员 ---"
SQL mgr2 -e "SELECT MEMBER_HOST, MEMBER_PORT, MEMBER_STATE, MEMBER_ROLE FROM performance_schema.replication_group_members;"
echo "--- mgr1 重入后读取 ---"
SQL mgr1 -e "SELECT * FROM shop.t ORDER BY id;"

#!/usr/bin/env bash
# 24.2 生产版：真实 MySQL 8.0.46 XA 三场景 + 两条失败路径。
# 在远程服务器执行，复用一个已有 MySQL 容器（不新建、不删除任何容器/镜像/库表）。
# 只对自己新建的两张表 luban242_a.acc / luban242_b.acc 做 UPDATE，不碰任何已有数据。
# 用法：bash run.sh <mysql容器名> <root密码>
# 例：  bash run.sh luban251-mysql "$MYSQL_ROOT_PASSWORD"
set -u
CN="${1:?需要 MySQL 容器名}"
PW="${2:?需要 MySQL root 密码}"

q() { docker exec -i "$CN" sh -c "mysql --force -uroot -p$PW -v" 2>&1 | grep -v 'Warning: Using a password'; }

reset() {
q <<SQL
UPDATE luban242_a.acc SET bal=1000 WHERE id=1;
UPDATE luban242_b.acc SET bal=2000 WHERE id=1;
SQL
}

echo "############ 环境 ############"
docker exec "$CN" mysql -uroot -p"$PW" -N -e 'SELECT VERSION()' 2>/dev/null | head -1
echo "############ 场景一：全票 yes → XA COMMIT ############"
reset
q <<'SQL'
XA START "g1a"; UPDATE luban242_a.acc SET bal=bal-100 WHERE id=1; XA END "g1a"; XA PREPARE "g1a";
XA START "g1b"; UPDATE luban242_b.acc SET bal=bal+100 WHERE id=1; XA END "g1b"; XA PREPARE "g1b";
XA RECOVER;
XA COMMIT "g1a"; XA COMMIT "g1b";
SELECT * FROM luban242_a.acc; SELECT * FROM luban242_b.acc;
XA RECOVER;
SQL

echo "############ 场景二：收齐投票后协调者崩溃 → XA RECOVER → presumed abort ############"
reset
q <<'SQL'
XA START "g2a"; UPDATE luban242_a.acc SET bal=bal-50 WHERE id=1; XA END "g2a"; XA PREPARE "g2a";
XA START "g2b"; UPDATE luban242_b.acc SET bal=bal+50 WHERE id=1; XA END "g2b"; XA PREPARE "g2b";
SQL
echo "---- 协调者连接已断开（本次会话结束）；新连接 RECOVER ----"
q <<'SQL'
XA RECOVER;
SELECT * FROM luban242_a.acc; SELECT * FROM luban242_b.acc;
SQL
echo "---- 协调者恢复：日志里无 commit 决定 → presumed abort，回滚两个分支 ----"
q <<'SQL'
XA ROLLBACK "g2a"; XA ROLLBACK "g2b";
XA RECOVER;
SELECT * FROM luban242_a.acc; SELECT * FROM luban242_b.acc;
SQL

echo "############ 场景三：某参与者 prepare 失败（投 no）→ 全局 abort ############"
reset
q <<'SQL'
XA START "g3a"; INSERT INTO luban242_a.acc VALUES (1, 5000); XA END "g3a"; XA PREPARE "g3a";
XA START "g3b"; UPDATE luban242_b.acc SET bal=bal+30 WHERE id=1; XA END "g3b"; XA ROLLBACK "g3b";
XA ROLLBACK "g3a";
SELECT * FROM luban242_a.acc; SELECT * FROM luban242_b.acc;
XA RECOVER;
SQL

echo "############ 失败路径一：prepare 前崩溃（active 事务随断连自动回滚）############"
reset
q <<'SQL'
XA START "g4a"; UPDATE luban242_a.acc SET bal=bal-77 WHERE id=1;
SQL
echo "---- 连接断开后，新连接查不到 g4a，余额回到 1000 ----"
q <<'SQL'
XA RECOVER;
SELECT * FROM luban242_a.acc;
SQL

echo "############ 失败路径二：COMMIT 一个不存在的 xid → XAE04 ############"
q <<'SQL'
XA COMMIT "no-such-xid";
XA ROLLBACK "ghost-xid";
SQL

echo "############ 收尾：余额复位（不删任何对象）############"
reset
q <<'SQL'
SELECT * FROM luban242_a.acc; SELECT * FROM luban242_b.acc;
SQL
echo "############ 结束 ############"

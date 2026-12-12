# 44.25 MySQL 运维与故障处置 示例区

对应正文：[44.25 MySQL 运维与故障处置](../../../v2/L4-组件与技术/44-数据库/44.25-MySQL运维与故障处置.md)

两层演示：

- **原理版** `principle/main.go`：不连数据库，把 binlog 三种行事件反写成补偿 SQL，回答「闪回到底算什么」。
- **生产版** `code/` 下的 SQL 文件：在真实 MySQL 8.0.46 上跑误删/闪回、自增空洞、ID 上限、分区、权限、kill，回答「值班时敲什么、回显长什么样」。

## 真实回显

`raw/` 里的文件都是 2026-12-13 远程 Ubuntu 24.04.1 / Docker 29.10.2 / `mysql:8.0.46` 的原始输出（容器 `luban4425-mysql` 与 `luban4425-replica`）：

- `01-principle-flashback.txt`：本机 `go run main.go` 的三条反写 SQL。
- `02-delete-and-flashback.txt` / `03-binlog-files.txt`：删行前后位点、临时库回灌、`sql_safe_updates` 的 ERROR 1175。
- `04-autoinc-holes.txt`：计数器 3→4→5→6→7→14，批量预分配与只读变量 ERROR 1238。
- `05-id-exhaustion.txt`：`INT UNSIGNED` 的 ERROR 1062 与 `BIGINT UNSIGNED` 的 ERROR 1467。
- `06-partition-pruning.txt` / `07-partition-bulk-setup.txt` / `08-drop-partition-vs-delete.txt`：分区裁剪、10 万行对照、ERROR 1503。
- `09-permissions.txt` / `10-permissions-edge.txt`：库级授权对老连接生效、全局授权不生效、脏权限表的 1410/1045、老语法 1064。
- `11-kill-query.txt`：KILL QUERY 后线程从 `Query` 变 `Sleep`。
- `12-delayed-replica-config.txt` / `13-delayed-replica-status.txt`：`SOURCE_DELAY=10` 的配置与 `Replica_SQL_Running_State`。

## 跑法

远程主机上先起源库（用 docker exec，不映射端口）：

```bash
docker run -d --name luban4425-mysql -e MYSQL_ROOT_PASSWORD=<自己设> mysql:8.0.46 \
  --server-id=44251 --log-bin=mysql-bin --binlog-format=ROW --binlog-row-image=FULL \
  --gtid-mode=ON --enforce-gtid-consistency=ON \
  --innodb-buffer-pool-size=32M --max-connections=50
# 探活要等 SELECT 1 成功，mysqladmin ping 会在临时实例阶段假成功
docker exec -i luban4425-mysql mysql -uroot -p<pw> < code/01-delete-flashback.sql
docker exec -i luban4425-mysql mysql --force -uroot -p<pw> < code/02-autoinc.sql
docker exec -i luban4425-mysql mysql --force -uroot -p<pw> < code/03-id-limit.sql
docker exec -i luban4425-mysql mysql --force -uroot -p<pw> < code/04-partition.sql
```

原理版：

```bash
cd principle && go run main.go
```

延迟从库需要第二个 MySQL 容器（共享机内存紧张，本次额外加了 2GB swap）：

```bash
docker run -d --name luban4425-replica -e MYSQL_ROOT_PASSWORD=<自己设> mysql:8.0.46 \
  --server-id=44252 --log-bin=mysql-bin --relay-log=relay-bin \
  --gtid-mode=ON --enforce-gtid-consistency=ON \
  --innodb-buffer-pool-size=16M --performance-schema=OFF --skip-replica-start
# 在源库建复制用户后，从库执行：
# CHANGE REPLICATION SOURCE TO SOURCE_HOST='<源库容器IP>', SOURCE_USER='repl',
#   SOURCE_PASSWORD='<密码>', SOURCE_AUTO_POSITION=1, SOURCE_DELAY=10;
# START REPLICA;
```

## 已知边界与浮动说明

- 镜像里没有 `mysqlbinlog` 可执行文件，`Delete_rows` 事件正文与 `TRUNCATE` 的 statement 正文未解码；反写 SQL 是按已知行数据手写后回灌验证的。要看到 `### DELETE FROM` 行镜像，先准备 `mysqlbinlog`。
- `information_schema.tables.AUTO_INCREMENT` 在本次实验中读到旧值 3，而 `SHOW CREATE TABLE` 是 14；排查跳号以后者为准。
- `DROP PARTITION` 2098ms、`DELETE` 5596ms 只是本次 10 万行/3.3 万行历史的结果，比例随规模与机器负载浮动，勿外推到亿级。
- `row_id` / `max_trx_id` 的 2⁴⁸ 上限来自课程口径，本次未推到该值，未验证。
- 权限实验里 `CREATE USER` 的 ERROR 1396 未复现；`FLUSH PRIVILEGES` 前后登录都是 ERROR 1045。正文已按实测改写。
- 本轮没有主动删除远程任何容器、用户、数据库或文件；共享服务器上的外部清理进程在实验结束后移除了本次容器，原始回显已全部保存在 `raw/`。
- 延迟从库的 `SOURCE_DELAY=10` 与两个复制线程状态已实测，但「误删后 10 秒窗口内取回数据」的完整演练没跑完：从库在赶上积压事务前被外部清理，缺的是能持续运行的从库实例。

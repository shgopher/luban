# 7.18 有状态应用实战：StatefulSet 跑 MySQL 主从

对应书稿：[7.18 有状态应用实战：StatefulSet、MySQL 主从](../../../v2/L0-运行时底座/7-容器编排/7.18-有状态应用实战-MySQL主从.md)。

本目录给两层演示：

| 层 | 内容 | 能否独立跑 | 真实回显 |
|---|---|---|---|
| 原理版 | `principle/main.go`：序号 → 角色 / server-id / PVC / DNS / 位点 → SQL | 不依赖 K8s 或 MySQL | `raw/local-principle.txt`、`raw/remote-principle.txt` |
| 生产版 | `production/*.sh`：远程 Ubuntu + Docker 上真跑 MySQL 8.0.46 主从 | 需要 Docker 与 mysql:8.0 镜像 | `raw/production-final.txt` |

两层用同一组账对拍：序号 0/1/2 分别是主/从/从，server-id 是 100/101/102；位点语法是 `mysql-bin.<序号>:<偏移>`。生产版用另一组真实数据（真实主库生成的 binlog 文件与偏移），正文已写明“这是另一组数据”。

## 原理版：本机 + 远程逐字对拍

本机 Go 1.27.1/darwin 与远程 Ubuntu 24.04.1 / Go 1.24.5/linux 输出逐字一致，输出 sha1 `a3c6c855ad7ec54c18b2e197550be2dd2cecf7b1`，`go vet` 干净。

```bash
cd principle
GO111MODULE=off go run main.go > ../raw/local-principle.txt
shasum -a 1 ../raw/local-principle.txt

# 远程（公钥 BatchMode；口令不落盘）
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 GO111MODULE=off go build -o /tmp/l718-principle main.go
scp -o BatchMode=yes /tmp/l718-principle root@189.24.91.75:/tmp/l718-principle
ssh -o BatchMode=yes root@189.24.91.75 '/tmp/l718-principle > /tmp/l718-remote-principle.txt'
```

真实回显（7 行）：

```text
HOST=mysql-0 ORDINAL=0 ROLE=master SERVER_ID=100 CONFIG=master.cnf PVC=data-mysql-0 DNS=mysql-0.mysql
HOST=mysql-1 ORDINAL=1 ROLE=slave SERVER_ID=101 CONFIG=slave.cnf PVC=data-mysql-1 DNS=mysql-1.mysql
HOST=mysql-2 ORDINAL=2 ROLE=slave SERVER_ID=102 CONFIG=slave.cnf PVC=data-mysql-2 DNS=mysql-2.mysql
DUMP_LINE=-- CHANGE MASTER TO MASTER_LOG_FILE='mysql-bin.000003', MASTER_LOG_POS=857;
SQL=CHANGE MASTER TO MASTER_HOST='mysql-0.mysql', MASTER_USER='repl', MASTER_PASSWORD='replpass', MASTER_LOG_FILE='mysql-bin.000003', MASTER_LOG_POS=857; START REPLICA;
SKIP_GATE=exist:/var/lib/mysql/mysql -> clone skipped
REPLAY_GATE=marker:.replicated exists -> init skipped
```

## 生产版：远程 Docker 上的 MySQL 8.0.46

验证环境：Ubuntu 24.04.1 LTS / 内核 6.8.0-48-generic / Docker 29.10.2 / 服务端 `mysql:8.0` = 8.0.46。远程目录 `/root/luban718b-verify-20261216/`，只新建 `luban718*` 自建容器、卷、网络。

```bash
# 一次性创建（脚本检测到同名对象会拒绝重复运行，不会覆盖既有数据）
PREFIX=luban718b bash production/run.sh

# 连贯证据脚本（在上面的两容器上重放闭环，落盘 production-final.txt）
bash production/final.sh
```

`production/run.sh` 做四件事：用 Init Container 语义按 `$HOSTNAME` 生成 server-id 与角色配置；起主库容器（DNS 别名 `mysql-0.mysql`、独立卷 `luban718b-data-0`）并造数据；用 `mysqldump --single-transaction --source-data=2` 取一致性快照；起从库容器并导入。完整 345 行真实回显在 `raw/production-final.txt`。

关键真实回显摘录：

```text
$ docker exec luban718b-mysql-0 mysql -N -B -uroot -e "SELECT VERSION(), @@server_id, @@log_bin;"
8.0.46  100     1
$ docker exec luban718b-mysql-1 sh -c 'getent hosts mysql-0.mysql'
172.20.0.2      mysql-0.mysql
-- CHANGE MASTER TO MASTER_LOG_FILE='mysql-bin.000003', MASTER_LOG_POS=2773;
                  Source_Host: mysql-0.mysql
           Replica_IO_Running: Yes
          Replica_SQL_Running: Yes
```

`run.sh` 首次跑时把 `super_read_only=ON` 放进从库的启动配置，MySQL 初始化阶段建库被拒，真实报错保存在 `raw/failure-super-readonly-init.txt`：

```text
ERROR 1290 (HY000) at line 1: The MySQL server is running with the --super-read-only option so it cannot execute this statement
```

修法已写回脚本：初始化阶段不打开这个开关，导入 dump、配完复制再 `SET GLOBAL super_read_only=ON`。

## 三条真实失败路径与可退

1. **从库误写**：`INSERT` 报 `ERROR 1290`，这是 `super_read_only` 的保护。
2. **位点写错**：把 binlog 文件改成 `mysql-bin.999999`，I/O 线程报 `Got fatal error 1236 ... Could not find first log file name in binary log index file`，SQL 线程仍为 `Yes`。
3. **重复初始化**：重放 dump 触发 `ERROR 1062`；正解是 `.replicated` 一次性标记（回显 `SKIP: .replicated exists -> init skipped`），不是依赖 `sql_slave_skip_counter` 兜底。

可退路径：报错后查主库 `SHOW MASTER STATUS`，把从库位点改成主库**当前**位点再 `START REPLICA`，写新行确认追上。真实回显里从 `mysql-bin.000003:3070` 恢复后两个线程都回到 `Yes`、`Seconds_Behind_Source: 0`。注意不能用 dump 里的旧位点，否则重复执行已提交事务会撞 1062。

## 验证边界

- 本轮验证 MySQL 复制机制与初始化脚本，不是 K8s 控制器。Docker 网络别名 ≠ Headless Service 对象，Docker 命名卷 ≠ PVC；`mysql-sts.yaml` 保留在目录里，但未取得可复跑的 kind 部署证据，因此 K8s 部署这一层标“未验证 + 缺三节点 kind 集群与 CSI 存储”。
- `mysql:8.4` 是否移除 `CHANGE MASTER TO` 未验证，缺 8.4 环境；8.0.46 的 dump 仍输出旧写法，脚本按旧写法解析。
- 生产示例使用空密码与复制账号明文，仅供验证；生产环境必须改成 Secret + 强密码 + TLS。

## 清理（本次未执行）

远程既有对象一概不删；以下命令只清理本示例自建对象，确认不再需要回显时再手工执行：

```bash
docker rm -f luban718-mysql-0 luban718b-mysql-0 luban718b-mysql-1
docker volume rm luban718-data-0 luban718-data-1 luban718-conf-0 luban718-conf-1 \
  luban718b-data-0 luban718b-data-1 luban718b-conf-0 luban718b-conf-1
docker network rm luban718-net luban718b-net
```

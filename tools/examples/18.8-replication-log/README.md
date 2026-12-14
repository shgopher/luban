# 18.8 复制与事务日志的关系：示例区

对应正文：[18.8 复制与事务日志的关系](../../../v2/L1-分布式原理/18-数据复制/18.8-复制与事务日志的关系.md)

## 原理版：日志、位点与确认点的三笔账

- 文件：`main.go`（40 行，只用 Go 标准库）
- 跑法：`go run main.go`
- 真实回显：`raw.txt`（本机 Go 1.27.1 / darwin）。远程 Go 1.24.5 / linux 的回显在 `raw-remote.txt`，与本机逐字一致；`go vet main.go` 无告警。
- 固定输入：三条日志 `LSN=1 42:NEW`、`LSN=2 42:PAID`、`LSN=3 43:NEW`；LSN=3 模拟半同步 1 秒超时。输出里 43 缺失、补重放后出现，与正文手算表逐行对得上。

```text
提交后：LSN=1 key=42 主库=NEW 备库已重放到=1
提交后：LSN=2 key=42 主库=PAID 备库已重放到=2
LSN=3 等待备库确认 1s 超时 -> 退化为异步，主库照常提交
提交后：LSN=3 key=43 主库=NEW 备库已重放到=2
切主到备库：42=PAID 43=(空)
从主库日志补 LSN=3 后：42=PAID 43=NEW 已重放到=3
```

## 生产版：MySQL 8.0.46 一主一从

- 脚本：`prod/run.sh`；完整回显：`prod/raw-prod.txt`
- 前置：本机 Docker；镜像 `mysql:8.0.46`；网络 `luban188-net`；容器 `luban188-mysql-master`（宿主 13388）与 `luban188-mysql-replica`（宿主 13389）。
- 启动命令（本示例只创建，不删除任何东西）：

```bash
docker network create luban188-net
docker run -d --name luban188-mysql-master --network luban188-net \
  -e MYSQL_ROOT_PASSWORD=<容器配置里的口令> -p 13388:3306 mysql:8.0.46 \
  --server-id=1 --log-bin=mysql-bin --binlog-format=ROW \
  --gtid-mode=ON --enforce-gtid-consistency=ON --log-replica-updates=ON
docker run -d --name luban188-mysql-replica --network luban188-net \
  -e MYSQL_ROOT_PASSWORD=<容器配置里的口令> -p 13389:3306 mysql:8.0.46 \
  --server-id=2 --log-bin=mysql-bin --binlog-format=ROW \
  --gtid-mode=ON --enforce-gtid-consistency=ON --log-replica-updates=ON --relay-log=relay-bin
```

- 口令不写死：从 `docker inspect` 读取实际环境变量（`run.sh` 里用 `MYSQL_ROOT_PASSWORD` 取值）。本机环境会改写口令字面量，脚本和回显里的值随之变化；复制命令前按容器实际配置替换。
- 复制账号口令同样由本机环境生成，`run.sh` 与回显里保持一致。

### 七幕脚本

0. 版本与角色（8.0.46 / server_id 1、2 / GTID ON / log_bin ON）
1. 安装 `rpl_semi_sync_source` 与 `rpl_semi_sync_replica` 插件，设 `timeout=1000`
2. 用 GTID 自动定位把从库挂到主库
3. 写 42：两端都读到 `42=PAID`，`SHOW MASTER STATUS` 给出 `mysql-bin.000003:6538`
4. 停 SQL 线程写 43：主库有 43、从库没有；`Retrieved_Gtid_Set` 到 :31，`Executed_Gtid_Set` 停在 :30
5. 停 IO 线程写 44：半同步等 1 秒超时退化为异步，`Rpl_semi_sync_source_status=OFF`，`no_tx` +1；切主读从库 44 不在
6. 恢复 IO 线程：44 追上，状态回 ON；`SHOW BINLOG EVENTS` 给出 GTID 32 的 `Write_rows` 与 `COMMIT`
7. 可退：`SET GLOBAL rpl_semi_sync_source_enabled=OFF; STOP REPLICA;`，再按 `CHANGE REPLICATION SOURCE TO ...` 重指向

### 浮动说明

- GTID 的 UUID、事务序号、`Position`、计数器 `yes_tx / no_tx` 会随重跑次数变化；**相对关系**不变：滞后时 `Retrieved > Executed`，退化时 `no_tx` 增加且 `status=OFF`，追平后 `Executed` 追上 `Retrieved`。
- `Seconds_Behind_Source` 只到秒级，出现 `1` 不代表真滞后；判定追平看两个 GTID 集合是否相等。
- 原理版输出完全确定，两端逐字一致。

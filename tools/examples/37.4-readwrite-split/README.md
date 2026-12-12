# 37.4-readwrite-split：读写分离的两层演示

[37.4 读写分离](../../../v2/L3-质量属性/37-扩展性/37.4-读写分离.md) 的配套示例，分两层：

- `principle/main.go`：不连数据库，用整数毫秒当逻辑时钟，手算「延迟 200ms / 1200ms」「窗口 300ms」「位点等待 1000ms / 500ms」四种组合，`go run` 输出固定。
- `production/main.go`：真连 MySQL 8.0.46 主库 + 从库（GTID 复制），复现「刚下单查不到订单」、`Seconds_Behind_Source` 失真、心跳表测可见延迟、GTID 等待超时回落、从库超只读拒绝写入、切主前 GTID 校验与一键回退。

环境：Apple M1 / macOS / Go 1.27.1 / Docker 29.9.2 / MySQL 8.0.46（`docker.m.daocloud.io/library/mysql:8.0.46`）/ `github.com/go-sql-driver/mysql` v1.11.0。

## 一、原理版：纯 Go，不用装数据库

```bash
cd tools/examples/37.4-readwrite-split
GO111MODULE=off go run principle/main.go
```

真实输出（`raw/principle-2026-12-13.txt`）：

```text
A t=0   纯读从库：命中=false（未命中，用户看到「订单不存在」）
A t=0   写后读主(窗口300ms)：主库 金额=9900
A t=250 窗口内回落从库：命中=true 金额=9900（200ms 时已追平）
B t=400 窗口已过读从库：从库 命中=false（数据要到 t=1200 才到）
B t=1200 位点等待成功：从库命中=true 金额=19900
B t=900 位点等待(500ms)超时：回主库命中=true 金额=19900
```

全部数字来自程序里的 `lag` 与 `now`，无随机数、无 `time.Sleep`。

## 二、生产版：一主一从两个真实 MySQL

### 起容器（本机新建，不动任何远程对象）

先设两个环境变量（示例用占位，换成你自己的密码）：`export LUBAN374_ROOT_PASSWORD=<你的root密码>`、`export LUBAN374_REPL_PASSWORD=<你的复制密码>`。程序从前者读取 root 密码，代码里不写死。

```bash
docker network create luban374-net
docker run -d --name luban374-master --network luban374-net \
  -e MYSQL_ROOT_PASSWORD=$LUBAN374_ROOT_PASSWORD -e MYSQL_DATABASE=shop \
  -p 13394:3306 docker.m.daocloud.io/library/mysql:8.0.46 \
  --server-id=3741 --log-bin=mysql-bin --binlog-format=ROW \
  --gtid-mode=ON --enforce-gtid-consistency=ON --log-replica-updates=ON
docker run -d --name luban374-replica --network luban374-net \
  -e MYSQL_ROOT_PASSWORD=$LUBAN374_ROOT_PASSWORD -e MYSQL_DATABASE=shop \
  -p 13395:3306 docker.m.daocloud.io/library/mysql:8.0.46 \
  --server-id=3742 --relay-log=relay-bin \
  --gtid-mode=ON --enforce-gtid-consistency=ON \
  --log-replica-updates=ON --skip-replica-start
# 等两个实例都能 ping 通（每个最多等 60 秒）
for c in luban374-master luban374-replica; do
  for i in $(seq 1 60); do
    docker exec "$c" mysqladmin ping -uroot -p$LUBAN374_ROOT_PASSWORD --silent && break
    sleep 1
  done
done
docker exec luban374-master mysql -uroot -p$LUBAN374_ROOT_PASSWORD -e \
  "CREATE USER IF NOT EXISTS 'repl'@'%' IDENTIFIED WITH mysql_native_password BY '$LUBAN374_REPL_PASSWORD'; \
   GRANT REPLICATION SLAVE ON *.* TO 'repl'@'%'; FLUSH PRIVILEGES;"
docker exec luban374-replica mysql -uroot -p$LUBAN374_ROOT_PASSWORD -e \
  "CHANGE REPLICATION SOURCE TO SOURCE_HOST='luban374-master', SOURCE_USER='repl', \
   SOURCE_PASSWORD='$LUBAN374_REPL_PASSWORD', SOURCE_AUTO_POSITION=1, GET_SOURCE_PUBLIC_KEY=1; \
   START REPLICA;"
```

示例回显来自沿用上面参数创建的同名容器（未加 `--rm`）；读者可自行加 `--rm`，停止容器即移除。程序每次只重建自己的 `orders_374` / `hb_374` 两张表，不碰库里其他对象。

### 跑程序

```bash
cd tools/examples/37.4-readwrite-split/production
LUBAN374_ROOT_PASSWORD=$LUBAN374_ROOT_PASSWORD GOFLAGS=-mod=mod GOPROXY=off go run .                 # 正常路径 + 两条失败路径
LUBAN374_ROOT_PASSWORD=$LUBAN374_ROOT_PASSWORD GOFLAGS=-mod=mod GOPROXY=off go run . -read-mode=master  # 回退：全部读走主库
LUBAN374_ROOT_PASSWORD=$LUBAN374_ROOT_PASSWORD GOFLAGS=-mod=mod GOPROXY=off go run . -lag-wait-ms=0     # 停 IO 后不等待，采样监控的另一时序
```

真实输出（`raw/production-2026-12-13.txt`）：

```text
【正常】读从库 id=1 → amount=100；IO=Yes SQL=Yes Seconds_Behind_Source=0
【失败1】纯读从库 id=2 → sql: no rows in result set（用户看到「订单不存在」）
【修复1】写后读主窗口/回退模式 → 主库 amount=9900
【监控】IO=No SQL=Yes Seconds_Behind_Source=NULL；Retrieved=…:1-82；Executed=…:1-82
【监控】心跳表：从库最新心跳距今 0.4 秒（端到端可见延迟）
【修复2】WAIT_FOR_EXECUTED_GTID_SET 返回 1（1=超时）
【修复2】超时回落主库 → amount=9900（用一次主库读换正确性）
【切主】拒绝：主库 GTID …:1-83，从库只执行到 …:1-82；未追平不能顶上
【失败2】从库写入 → Error 1290 (HY000): The MySQL server is running with the --super-read-only option so it cannot execute this statement
【恢复】从库已追平 id=2，Seconds_Behind_Source=0
【回退】read-mode=sticky → 当前读路由：写后读主窗口，主库 amount=9900；从库保留只读排错
```

回退那次（`raw/production-rollback-2026-12-13.txt`）末行：

```text
【回退】read-mode=master → 当前读路由：100% 读主库，主库 amount=9900；从库保留只读排错
```

### 浮动说明

- GTID 末尾的 `1-N` 每次运行递增，取绝对值无意义；看的是「主库 N+1、从库 N」这个差值。
- `Seconds_Behind_Source` 在停 IO 后的不同采样时刻可能出现 `NULL` 或 `0`；本目录保留的回显是 `NULL`。两种值都不能证明数据最新，判断要靠心跳表与 GTID。
- 心跳延迟 `0.3–0.6 秒`来自固定的 300ms 采样等待 + Go/MySQL 调用开销；换机器会漂，量级不变。
- 客户端 IP、server_uuid 会随容器重建变化，正文不写死。
- 清理实验容器用 `docker stop luban374-master luban374-replica`（如加了 `--rm` 会自动移除）；不删远程任何对象。

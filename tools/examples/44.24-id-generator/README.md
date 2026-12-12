# 44.24-id-generator：把「发号」跑成可复现的数字

[44.24 发号器与全局 ID：号段、Snowflake、时钟回拨](../../../v2/L4-组件与技术/44-数据库/44.24-发号器与全局ID.md) 的配套实验。两层并列：

- **原理版** `principle/main.go`：注入固定毫秒时间戳，手算与输出逐位对账，回答「位是怎么切的、回拨为什么会重号」；
- **生产版** `prod/main.go`：Go + MySQL 8.0.46 的号段分配器，真实建表、真实并发、真实失败路径，回答「线上怎么发号」。

## 里面有什么

| 路径 | 作用 |
|---|---|
| `principle/main.go` | 64 位切割 / 反解 / 回拨前后对比 / 低 QPS 分片倾斜，`go run .` 不依赖任何中间件 |
| `principle-raw.txt`（在 `raw/`） | 原理版本机真实回显（Go 1.27.1 / macOS arm64） |
| `prod/main.go` | 号段分配器：`LAST_INSERT_ID(max_id + step)` 取段、双 buffer 预取、并发与失败路径 |
| `schema.sql` | `id_segment`、`t_order_4424` 两张表 |
| `run-remote.sh` | 远程一键复跑：重置本实验计数器 → 跑六个模式 → 打印库内状态 |
| `raw/remote-raw.txt` | 远程 MySQL 8.0.46 真实回显（口令已用 `$MYSQL_ROOT_PASSWORD` 占位） |

## 环境

| 项 | 值 |
|---|---|
| 远程系统 | Ubuntu 24.04.1 LTS，1 vCPU / 1.9 GB（与其它实验共用） |
| MySQL | `8.0.46`（镜像 `mysql:8.0.46`，容器 `luban4412-mysql`，127.0.0.1:13350） |
| Go | `1.27.1`（本地与远程同版本） |
| 驱动 | `github.com/go-sql-driver/mysql v1.9.3` |
| 隔离级别 | `REPEATABLE-READ`（默认）；`innodb_buffer_pool_size=134217728` |

## 跑法

原理版（任意机器，秒级完成）：

```bash
cd tools/examples/44.24-id-generator/principle
go run .
```

生产版（示例命令对应本项目的远程实验机；换机器只需改 DSN 与端口）：

```bash
# 1. 建表（在 MySQL 上执行 schema.sql）
docker exec -i luban4412-mysql mysql -uroot -p"$PW" < schema.sql

# 2. 交叉编译出 Linux 二进制（共享机别用 go run，会和其它会话抢 1 vCPU）
cd prod && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o prod-linux . && cd ..

# 3. 把 prod-linux 放到远程 /root/luban4424-lab/prod/prod，然后一键跑
bash run-remote.sh
```

口令只从 MySQL 容器的环境变量或 `IDGEN_DSN` 读取，**不写进源码、脚本或 raw 文件**。脚本里的 `UPDATE id_segment SET max_id=0` 只重置本实验自己的 biz 计数器；按项目约定，实验结束**不删除任何远程对象**（容器、库、表、行都保留）。

## 真实输出摘要

```text
# 原理版
天真实现  a=419430400000004096  b=419430400004198400  c=419430400000004096  a==c=true
防护实现  a=419430400000004096  b=419430400004198400  c=419430400004198401  a==c=false  回拨=1 次
c 反解  时间戳=1700000000001  机器位=1  序列=1
低 QPS 每毫秒一个，1000 个 ID 按 id%4 分片：[1000 0 0 0]

# 生产版
mode=once ... ids=[1 2 3 4 5 6 7 8 9]   当前段=[1,10] 备用段已就绪=true
重启：第一次 [1..5]、第二次 [11..15]，浪费区间 [6,10]，库里 max_id=20
并发：8000 个 ID，唯一 8000、重复 0、各 worker 单调递增=true，取号 9 次，389.9 ms
压测：2000 个 ID，逐条 UPDATE 50.90 s（2000 次）vs 号段 13.76 ms（2 次）
```

四条失败路径（回显全在 `raw/remote-raw.txt`）：

| 场景 | 真实报错 |
|---|---|
| biz 不存在 | `segment not found for biz=nosuch` |
| 别人拿着行锁不放 | `Error 1205 (HY000): Lock wait timeout exceeded; try restarting transaction` |
| 人为把 `max_id` 改回 0 | `Error 1062 (23000): Duplicate entry 'dup-…-1' for key 't_order_4424.PRIMARY'` |
| 连接池只有 1 条却先占用它再取号 | `fatal error: all goroutines are asleep - deadlock!` |

> 第四条是本次实验自己踩出来的：`mode=lock` 早期版本先 `db.Conn()` 占住唯一连接再让分配器取连接，Go 运行时直接判死锁。修复方式是 `SET SESSION ...` 后先把连接还回池。raw 里同时保留了失败与修复后的回显，不掩盖过程。

## 浮动说明

- 压测的 50.90 s 与 13.76 ms 是**同一次运行**的实测，差值受共享机负载影响很大；看**取号次数 2000 : 2** 与加速倍数，不要把绝对耗时当承诺。
- 并发吞吐 ≈ 20517 ID/s 受 1 vCPU 与同机其它容器影响，重跑会漂；唯一性、单调性、取号次数（9 次）是稳定判据。
- 原理版的时间戳是注入的固定值，输出逐位可复跑；生产版的 `max_id` 会随实验继续增长，重跑前脚本会重置本实验计数器。

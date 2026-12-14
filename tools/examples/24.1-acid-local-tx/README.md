# 24.1 ACID 与本地事务 · 示例区

对应节：[24.1 ACID 与本地事务](../../../v2/L1-分布式原理/24-分布式事务/24.1-ACID与本地事务.md)。

两层演示并列：

- **原理版**：纯 Go，用日志演示 A（原子）与 D（持久）怎么靠 undo/redo 做到，不连数据库，任何机器 `go run` 即可。
- **生产版**：连真实 MySQL 8.0.46，演示 A/C/I/D 四性与两条真实失败路径（锁等待超时 1205、死锁 1213）。

## 原理版

```bash
cd principle
go run main.go
```

真实回显见 `raw/principle-raw.txt`：

```
崩溃前内存余额：A=850 B=1100
恢复后余额：A=900 B=1100（T1 提交生效，T2 未提交被撤销）
```

要点：崩溃前 A=850 是 T2 改了一半的脏值；恢复后 A=900 是 T1 提交的值——redo 重放已提交、undo 撤销未提交。

## 生产版

前置：一台 MySQL 8.0.46（本机或 Docker 均可）。本例在远程服务器的临时容器 `luban241-mysql`（映射宿主 56461 端口）上跑过。

```bash
# 1 起库（远程临时容器，只新建）
docker run -d --name luban241-mysql \
  -e MYSQL_ROOT_PASSWORD=<你自己的口令> \
  -e MYSQL_DATABASE=luban241 \
  -p 56461:3306 mysql:8.0.46

# 2 设置 DSN（口令不进源码）
export LUBAN241_DSN='root:<口令>@tcp(127.0.0.1:56461)/luban241?parseTime=true&multiStatements=true'

# 3 编译运行（本机 Go 1.27.1；远程 Go 1.24.5 用交叉编译二进制）
cd production
go run main.go
```

真实回显见 `raw/production-raw.txt`（远程 MySQL 8.0.46）：

```
MySQL 8.0.46 · 表 accounts241 就绪，A=1000 B=1000
A 原子性：提交后 A=900 B=1100（合计恒为 2000）
A 回滚：重复主键错误码=1062，回滚后 A=900（50 没扣掉）
C 一致性：向唯一键 name 插入重复值，错误码=1062，被拒绝
I 隔离性(RC)：会话1 两次读 A：900 → 907（读到了会话2已提交的 +7）
失败路径1：锁等待超时，错误码=1205（等待 1 秒放弃）
失败路径2：死锁，c1 错误码=0（无错误） / c2 错误码=1213（InnoDB 回滚其中一个）
D 持久性：innodb_flush_log_at_trx_commit=1（1=每次提交 fsync）
可退：DROP TABLE accounts241（本演示只清自己的表，未删任何既有对象）
```

说明：

- **浮动项**：死锁由 InnoDB 随机选牺牲者，这次回滚的是 c2（报 1213），c1 无错；换一次可能反过来。锁等待与死锁的**错误码稳定**（1205 / 1213），谁被回滚不稳定。
- **失败路径 1** 的 1 秒来自 `innodb_lock_wait_timeout=1`，专门设短以便快速复现。
- **可退**：程序只 `DELETE` 和重建自己的 `accounts241` 表，不碰任何既有对象；清理时 `DROP TABLE accounts241` 即可。远程只新建了容器 `luban241-mysql` 与临时二进制，未删改任何既有对象。
- 口令从环境变量 `LUBAN241_DSN` 读取，源码与书稿都不含明文口令。

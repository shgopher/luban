# 25.1 乐观并发与悲观并发 · 示例区

对应正文：[25.1 乐观并发与悲观并发](../../../v2/L1-分布式原理/25-并发、冲突与幂等/25.1-乐观并发与悲观并发.md)。

本目录有两层演示：

- `principle/main.go`：四个写者被闸门卡在同一刻，分别演示「无保护 / 悲观互斥锁 / 乐观 CAS」三种结果。纯 Go 标准库，`go run` 即可，不需要数据库。
- `production/main.go`：真实 MySQL 8.0.46 + GORM v1.31.1 / mysql 驱动 v1.6.0，演示「无版本核对丢失更新」「乐观 CAS 冲突与重试」「悲观 FOR UPDATE 锁等待超时」三条路径。

## 一、原理版

```bash
cd principle
go run main.go
```

原始回显：`raw/principle-raw.txt`。四个写者、初值 0 时输出稳定：

```text
无保护       final=1  丢失=3
悲观(互斥锁) final=4  等待=3
乐观(CAS)    final=4  重试=3
```

「等待=3」是其余三个写者要排队次数的模型值，不是墙钟计时；「重试=3」是另外三个写者各失败一次后重读成功。把 `writers` 改成别的数，这两个数会跟着变成 `writers-1`。

## 二、生产版

实验环境：远程 Ubuntu 24.04.1，MySQL 8.0.46（Docker 容器 `luban251-mysql`，映射端口 56451），本机 Go 1.27.1 / darwin arm64。公网 IP 在书稿中匿名成 `203.0.113.10`，口令不写进仓库。

```bash
# 远程只创建、不删除；容器停止/删除留给持有者
ssh root@203.0.113.10 'docker run -d --name luban251-mysql \
  -e MYSQL_ROOT_PASSWORD=<你的口令> -e MYSQL_DATABASE=lab251 \
  -p 56451:3306 mysql:8.0.46'

# 本机连接串从环境变量读
export LUBAN251_DSN='root:<你的口令>@tcp(203.0.113.10:56451)/lab251?charset=utf8mb4&parseTime=True&loc=Local'
cd production
go run .
```

原始回显：`raw/production-raw.txt`。关键几行：

```text
A/B 都读到：version=0 status=created
无版本核对：A 写 paid_by_A，B 后写 paid_by_B：status=paid_by_B version=0
B 先提交 CAS(version=0)：影响行数=1
A 用旧 version=0 提交：影响行数=0（0 表示冲突）
A 重读 version=1 重试：影响行数=1
乐观重试成功：status=paid_by_A version=2
B 等待 2.2s 后报错：Error 1205 (HY000): Lock wait timeout exceeded; try restarting transaction
```

## 浮动说明

- `B 等待 2.2s` 里的 2.2 不是固定值：会话超时阈值设为 2 秒，实际回显会多出一点调度与网络往返时间。
- 无保护场景里「谁最后写」由程序里的通道顺序固定（B 后写），换成真实并发时不保证顺序，只保证**有一次更新被覆盖**。
- 失败路径有两条，均已实测：乐观冲突（影响行数 0）与悲观等锁超时（`ERROR 1205`）。
- 可退：程序结尾把实验行 `UPDATE ... SET status='created', version=0` 恢复初值；全程不删表、不删库、不删容器。

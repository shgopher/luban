# 22.5-boundary：理论边界的工程成本账

[22.5 理论边界对工程的含义](../../../v2/L1-分布式原理/22-故障模型与理论边界/22.5-理论边界对工程的含义.md) 的配套代码与真实回显。原理版把四条边界的算术跑出来；生产版把选择写进 MySQL 8.0.46 的策略行，并用唯一键演示「两将军的重复确认」如何被降级成一次落库。

## 1. 原理版：四条边界各算一笔账

```bash
cd tools/examples/22.5-boundary/principle
go run .        # Go 1.27.1 本机实测；远程 Go 1.24.5 逐字一致（raw-remote.txt）
go vet ./...    # 无告警
```

输出见 `principle/raw.txt`：f=1 时崩溃容错最少 3 副本、写要 2 票，拜占庭容错最少 4 副本、写要 3 票；3 副本切成 2|1，CP 让少数派拒写、AP 留下 1 处冲突；心跳 50ms 时 150ms 超时约 3 次心跳、300ms 约 6 次；确认到第 3 次仍需第 4 次。全部数字可手算，不依赖网络与时间。

## 2. 生产版：策略表 + 幂等键（MySQL 8.0.46）

远程环境：Linux 6.8.0-48-generic、Go 1.24.5、Docker 29.10.2 上新建的 `luban225-mysql` 容器（端口 13375）与 `lab225` / `lab225clean` 两个库。本轮**只新建**自己的容器、库、表与 `/tmp/luban225/` 目录，未删除任何既有对象；用户提供的 SSH 口令未使用、未落盘（公钥认证）。

```bash
# 在远程服务器上（DSN 里的口令是本示例自建测试库的口令，不是 SSH 口令）
mkdir -p /tmp/luban225
cd /tmp/luban225
# 拷入本目录 production/{go.mod,go.sum,main.go} 后：
go build -o boundary225 .
docker exec luban225-mysql mysql -uroot -pluban225Qa -e "CREATE DATABASE IF NOT EXISTS lab225;"
./boundary225 setup                       # 只建表、写两行策略
./boundary225 demo                        # 读策略 → CP 拒写 → 幂等键挡重发 → AP 对账
B225_DRYRUN=1 ./boundary225 demo          # 不写任何行，只演算判定（可退）
B225_DSN='root:wrong@tcp(127.0.0.1:13375)/lab225?parseTime=true' ./boundary225 demo  # 错口令，rc=2
```

- `production/setup.txt`：MySQL 8.0.46 版本与建表回显。
- `production/raw.txt`：干净库上的首次回显：CP 多数派 `rows=1`、少数派拒写；重复键触发 `Error 1062 (23000): Duplicate entry 'pay-1001'`；`pay-1001` 实际只落 1 行；AP 两行 `feed-2001-A/B` 待对账。
- `production/raw-rerun.txt`：同库重跑，靠 `ON DUPLICATE KEY UPDATE` 仍稳定，行数不增长（3 行）。
- `production/dryrun.txt`：可退路径，不写库，rc=0。
- `production/fail-dsn.txt`：错误口令的真实 `Error 1045 (28000)`，rc=2。

程序里的 `ON DUPLICATE KEY UPDATE` 只是为了让演示可重复跑；「重复确认被挡」那一步刻意用**不带**该子句的纯 `INSERT`，才会看到真实的 1062 报错。

## 3. 两层如何对上

原理版算出 f=1 要 3 副本 / 2 票，生产版策略行里写的就是 `replicas=3, quorum=2`；原理版说 AP 会留下 1 处冲突，生产版对账查出 `feed-2001-A`、`feed-2001-B` 两行。数值同源，不是两套数。

## 可退 / 回滚

`B225_DRYRUN=1` 是默认可退开关：触发条件是「只想看边界判定、不想在库里留数据」。若要清掉示例数据，由使用者自己执行 `DELETE FROM lab225.transfer_225 WHERE idem_key LIKE 'pay-%' OR idem_key LIKE 'feed-%';`——本示例**不自动删数据**，远程既有对象一律不动。

## 浮动说明

- 两组 Go 输出完全确定；换 Go 版本只影响「两端一致」这一句的验证结果，不影响数字。
- MySQL 的 `rows=1` 只在干净库首次出现，重跑是 `rows=0`（`ON DUPLICATE KEY UPDATE` 未改行），这是预期，不是错误。
- 远端 SSH 在内存紧张时偶发 banner 超时，重试即恢复；超时只是环境问题，不代表程序失败。
- 八条默认假设里引用的其它章节（零信任、服务发现、云成本等）未在本轮复跑，正文标了「主场见对应节」，不在此重复验证。

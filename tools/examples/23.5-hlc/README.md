# 23.5-hlc：混合逻辑时钟（HLC）

[23.5 混合逻辑时钟](../../../v2/L1-分布式原理/23-时间、顺序与因果/23.5-混合逻辑时钟.md) 的配套代码与真实回显。两组代码都用**注入的假时钟**复跑回拨，不依赖机器当时的时间；生产版用真实 HTTP 在两个节点之间传 `(pt,l)`，再把事件写进真实 MySQL 表。

## 1. 原理版：八步手算

```bash
cd tools/examples/23.5-hlc/principle
go run .        # Go 1.27.1 本机实测；远程 Go 1.24.5 逐字一致（raw-remote.txt）
go vet ./...    # 无告警
```

输出见 `principle/raw.txt`：A 在同毫秒连发两步得 `(100,0)→(100,1)`；B 用 `now=99` 收到 `(100,1)` 得 `(100,2)`；B 的时钟从 103 回拨到 101，事件仍是 `(103,1)`；节点 C 预置 `(100,5)` 后收到 `(100,1)`，触发「本地与消息同 pt」分支得 `(100,6)`。八步分支覆盖更新规则的全部四种情况。

## 2. 生产版：两个 HTTP 节点 + MySQL 8.0.46

远程环境：Linux 6.8.0-48-generic、Go 1.24.5、Docker 29.10.2 上已有的 MySQL 8.0.46 实例（用户提供的服务器，地址不写入书稿）。本轮**只新建** `/tmp/luban235/` 目录、`lab235` 库与 `hlc_events_235` 表，未删除任何既有对象。

```bash
# 在远程服务器上；口令与已有的 13349 演示实例相同（见 24.9 示例区）
mkdir -p /tmp/luban235
cd /tmp/luban235
# 拷入本目录 production/{go.mod,go.sum,main.go} 后：
go build -o hlc235 .
./hlc235 setup                       # 只建库建表，输出 MySQL 版本
./hlc235 demo                        # 十步：两次消息传递 + 两次故障注入 + 真 SQL 查询
HLC235_DRYRUN=1 HLC235_RUN=dry ./hlc235 demo   # 不写库
HLC235_DSN='root:wrong@tcp(127.0.0.1:13349)/lab235?parseTime=true' ./hlc235 demo  # 错误口令，rc=2
```

- `production/raw.txt`：完整十步回显（远程真跑），含两条 HTTP 消息、时钟回拨、真 SQL 查询与坏消息 HTTP 400。
- `production/setup.txt`：远程建库建表与版本回显。
- `principle/raw-remote.txt`：远程 Go 1.24.5 的原理版回显，与本机 `raw.txt` 逐字一致；两端 `go vet ./...` 均无告警。
- `production/fail-dsn.txt`：远端错误口令的真实报错 `Error 1045 (28000): Access denied ...`，退出码 2。
- `production/fail-dsn-local.txt`：本机错误 DSN 的报错（连接被拒），作为环境差异对照。
- `production/dryrun.txt`：远端 dry-run 回显，`run_id=dry` 计数 0 行，坏消息路径仍返回 HTTP 400。
- `production/rerun-count.txt`：同 `run_id=r1` 再跑一次，计数仍为 6 行。

程序只使用 `127.0.0.1:38081` 与 `127.0.0.1:38082` 两个回环端口，进程退出即关闭监听。可退用 `HLC235_DRYRUN=1`：触发条件是只想看时间戳推导、不想在库里留数据时；不执行任何删除，清理既有对象需要单独确认。

## 3. 两层如何对上

原理版与生产版用**同一组**假时钟数：A 起于 100、B 起于 99，B 的时钟先跳到 103 再回拨到 101。生产版的 `e1`–`e6` 与原理版的 `Tick/Recv` 规则逐字相同，只是多了 HTTP 传输与 SQL 落库。生产版里的物理分量是故障注入值，不是机器真实时间；这一点在正文也写明。

## 浮动说明

- 两组 Go 输出完全确定，不随机器与时间浮动；换 Go 版本只会改变版本行。
- MySQL 的 `ON DUPLICATE KEY UPDATE` 让同 `run_id` 重跑覆盖同一批主键，所以计数稳定是 6；新增 `run_id` 才会新增行。
- 远端 SSH 在内存紧张时曾出现 banner exchange 超时，恢复后上述命令全部重跑成功；超时只是环境问题，不代表程序失败。
- CockroachDB / MongoDB 的公开资料说法未在本轮复跑，缺对应版本的可访问实例，正文已标「未验证」。

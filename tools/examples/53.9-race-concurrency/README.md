# 53.9 竞态检测与并发测试 · 示例区

对应章节：[53.9 竞态检测与并发测试](../../../v2/L5-工程效能/53-测试与质量保障/53.9-竞态检测与并发测试.md)。

两套并列演示：**原理版**是一个 8 goroutine 抢加计数的最小模块（`counter` / `counterfixed`），给定输入 8×1000 次加一，手算期望 8000，真实输出要么报 `WARNING: DATA RACE`、要么丢更新；**生产版**是 `synctest` 假时钟 + `-timeout` goroutine dump + goleak 泄漏检测 + 压力组合，每条都有真实回显与可退命令。

## 目录

| 路径 | 作用 |
|---|---|
| `counter/` | 有竞态的最小样本：`n++` 裸字段 |
| `counterfixed/` | 修复版：`atomic.Int64` |
| `synctest/` | 假时钟：30 秒防抖在 0.00 秒测完 |
| `realtime/` | 对照组：同样的定时，真实时钟真等 60ms |
| `deadlock/` | `-timeout` 打印 goroutine dump 的样本 |
| `leak/` | goleak 抓 goroutine 泄漏（独立 go.mod） |
| `raw/local-native.txt` | 7 条路径全部真实回显（本地 go1.27.1） |
| `raw/remote-docker.txt` | 远程 Docker 因宿主 OOM 只拿到 9 行环境回显（如实保留） |
| `raw/verification-attempts.txt` | 远程 → 远程 Docker → 本地 Docker → 本地原生的完整尝试记录 |

## 跑法

前置：Go 1.25+（synctest 从 1.25 进入标准库），`-race` 需要 CGO_ENABLED=1 与 gcc。

```bash
cd tools/examples/53.9-race-concurrency

# 原理版：有竞态版本，-race 抓 DATA RACE（rc=1）
go test -race -count=1 -run TestCounterParallel ./counter

# 修复版：-race 全绿
go test -race -count=10 -run TestCounterParallel ./counterfixed

# 生产版：假时钟 0.00 秒测完 30 秒防抖
go test -race -count=1 -v ./synctest

# 对照：真实时钟缩放版真等 60ms
go test -count=1 -v ./realtime

# 压力组合
go test -race -count=20 -cpu=1,2,4 -shuffle=on -timeout=60s ./counterfixed

# 死锁：-timeout=2s 打印所有 goroutine 栈
LUBAN539_DEADLOCK=1 go test -timeout=2s -run TestDeadlock ./deadlock

# 泄漏检测：goleak 抓不退出 goroutine（独立模块）
cd leak && go test -count=1 -v ./...

# 可退：PR 只跑核心包，压力/死锁/泄漏移出 PR
cd .. && go test -race -count=1 ./counterfixed ./synctest ./realtime
```

一条命令复跑全部（需 Go 1.25+，本机内存≥2GB）：把 `raw/local-native.txt` 里的命令依次执行即可；`run-remote.sh` 是远程 Docker 版脚本，远程宿主内存不足时会在 `-race` 编译阶段 OOM，已在 `raw/verification-attempts.txt` 记录。

## 真实输出与验证环境

- 最终采用：**本地原生 go1.27.1 darwin/arm64**（CGO_ENABLED=1），7 条路径全部真实回显，见 `raw/local-native.txt`。
- 优先尝试的远程服务器与远程 Docker 均因宿主内存不足（load 17.92、可用约 336MB）在 `-race` 编译阶段 OOM（exit 137）；已如实保留回显，未用"预期输出"替代。详见 `raw/verification-attempts.txt`。
- 浮动说明：`DATA RACE` 报告里的地址（`0x00c000...`）和 goroutine 编号每次都变，正文明确让读者忽略；计数 `7228` 是某一次丢更新的真实值，重跑会得到别的数，但都小于 8000。synctest 用例的 `(0.00s)` 稳定；真实时钟对照的 `60.700875ms` 会随机器浮动，都略大于 60ms。

## 清理

远程只创建了 `/root/luban539-20261216/`（本次 scp 上去的示例副本），未删除远程任何既有内容；容器一律 `--rm`；本地 `/tmp/luban539-synctest.test` 等临时二进制为编译产物，可直接删除，不影响仓库。

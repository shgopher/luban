# 21.1 共识问题定义：配套代码

对应正文：[21.1 共识问题定义](../../../v2/L1-分布式原理/21-共识与选主/21.1-共识问题定义.md)

两层演示：

- `principle/`：纯 Go，无网络、无第三方依赖。给定一组节点的「提议」与「决定」，逐条判定一致性 / 有效性 / 终止性；再穷举两个多数派的交集，把 `2f+1`、`3f+1` 的算术跑出来。
- `production/`：三个真实 `net/http` 节点，提议带任期号（term），值在同一任期拿到多数派才算决定。四个场景分别演示正常决定、有效性拦截、陈旧任期被挡（一致性）、少数派不成决定（终止性），外加 `-dry-run` 可退。

## 原理版

```bash
cd principle
go run .
```

真实回显：`raw/local-principle.txt`、`raw/remote-principle.txt`。本机 Go 1.27.1（darwin/arm64）与远程 Go 1.24.5（linux/amd64）输出逐字一致（`diff` 通过），两端 `go vet ./...` 均无告警。

```text
正常执行  ：一致性=true 有效性=true 终止性=true
脑裂执行  ：一致性=false(B 决定 1，与 0 冲突) 有效性=true 终止性=true
返回默认值：一致性=true 有效性=false(A 决定 0，但没人提过) 终止性=true
永远不决定：一致性=true 有效性=true 终止性=false(A 还没决定)
崩溃 f=1：n=3 f=1 q=2 → 任意两个多数派最小交集=1
拜占庭 f=1：n=4 f=1 q=3 → 最小交集=2（≥f+1）
```

## 生产版

前置：本机或远程有 Go（演示钉死 1.21 语法，实测本机 1.27.1、远程 1.24.5），端口 `58101`、`58102`、`58103` 空闲。程序自带三个 HTTP 节点，不连数据库、不写任何文件；口令、外部服务一概不涉及。

```bash
cd production
go build -o consensus211-prod .
./consensus211-prod -mode normal      # 三节点决定 7，三性质成立，rc=0
./consensus211-prod -mode validity    # 拒绝决定没人提过的 99，rc=3
./consensus211-prod -mode agreement   # 陈旧 term=1 被 term=2 挡住，rc=0
./consensus211-prod -mode minority    # 只有 1/3 节点可达，不决定，rc=3
./consensus211-prod -dry-run          # 只打印计划，不监听端口、不发请求，rc=0
```

真实回显：`raw/local-production.txt`、`raw/remote-production.txt`。两端除首行的环境标注外逐字一致（`diff` 通过）；三节点是进程内的 `net/http` 服务，退出即释放端口，不留后台进程。

```text
多数派成立（3≥2）→ 决定 value=7
A：term=1 value=7 / B：term=1 value=7 / C：term=1 value=7
校验：99 ∉ {已提议的值} → 拒绝决定 99
再用 term=1 value=9 发给 A → 陈旧任期 term=1 < 已见 term=2（HTTP 409）
成功接受 1/3，未达多数派 2 → 不决定
```

失败路径：有效性拦截（`rc=3`）、少数派不成决定（`rc=3`）、陈旧任期 `HTTP 409`。可退：`-dry-run` 不监听端口、不发请求；每次运行都是独立进程，结束即关闭全部节点，不修改任何既有对象。

## 边界

- 原理版只是「给定决定，判三性质」与「枚举多数派交集」，不是共识正确性证明；完整的安全性证明见 21.7（Raft 安全性证明）。
- 生产版的节点只实现「任期 fencing + 多数派接受」这一层骨架，不是完整 Raft/Paxos：没有日志、没有选主、没有持久化。它的价值是让三条性质与 `2f+1` 的边界在真实 HTTP 往返里可见，而不是省掉共识算法。
- `minIntersect` 用组合穷举，节点数大时组合爆炸；这里最多 `n=7`，只为把交集算术跑给人看，不是生产用的 quorum 计算器。
- 端口固定为 `58101-58103`，被占用时程序以 `rc=2` 退出并打印占用端口；换端口用 `-base-port`。

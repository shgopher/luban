# 21.3 Basic Paxos：配套代码

对应正文：[21.3 Basic Paxos：两轮投票、继承规则、活性边界](../../../v2/L1-分布式原理/21-共识与选主/21.3-BasicPaxos.md)

两层演示回答两个不同的问题：

- `principle/`：纯 Go，无网络、无文件。三个 `acceptor` 的内存状态跑出「阶段 1 继承已接受值」与「两个 proposer 交替抢编号选不出值」。输入、手算、输出三处对齐。
- `production/`：三个真实 `net/http` acceptor（端口 `58201-58203`），`prepare`/`accept` 走真实 HTTP 往返，承诺与已接受值写盘并在进程重启后读回。四种模式覆盖正常继承、旧编号被拒、活锁、可退。

## 原理版

```bash
cd principle
go vet ./...
go run .
```

真实回显（本机 Go 1.27.1 / darwin-arm64 与远程 Go 1.24.5 / linux-amd64 逐字一致）：`raw/local-principle.txt`、`raw/remote-principle.txt`。

```text
场景 1：第一次提案，3 个 acceptor 中 2 个同意即选定
  n=1 原提案="A" 继承(an=0,av="")→实提="A" 承诺=3/3 接受=3/3 chosen=true

场景 2：另一个 proposer 想改值（n=2 v=B），阶段 1 会强制继承 A
  n=2 原提案="B" 继承(an=1,av="A")→实提="A" 承诺=3/3 接受=3/3 chosen=true

场景 3：两个 proposer 交替抢编号，安全性没破但选不出值
  P1 prepare n=2 → 承诺 3/3（继承 an=0 av=""）
  P2 prepare n=3 → 承诺 3/3（继承 an=0 av=""）
  P1 accept  n=2 v="X" → 接受 0/3 chosen=false
  P1 prepare n=4 → 承诺 3/3（继承 an=0 av=""）
  P2 accept  n=3 v="Y" → 接受 0/3 chosen=false
  P2 prepare n=5 → 承诺 3/3（继承 an=0 av=""）
  P1 accept  n=4 v="X" → 接受 0/3 chosen=false
```

手算对照：3 节点多数派 `q=2`；场景 1 阶段 1 无人接受过提案（`an=0`），所以值仍是自己提的 `A`；场景 2 阶段 1 看到 `an=1, av="A"`，必须提 `A`；场景 3 每次 `accept` 前都有更高编号的 `prepare` 把 `promised` 抬高，`n < promised` 全部被拒。

## 生产版

前置：本机或远程有 Go（代码用 1.21 语法，实测本机 1.27.1、远程 1.24.5），端口 `58201`、`58202`、`58203` 空闲。每个模式传一个**独立数据目录**，避免沿用上次运行的状态；程序只在给定目录下写 `acceptor-A.json`、`acceptor-B.json`、`acceptor-C.json`，不连数据库、不访问外部服务。

```bash
cd production
go vet ./...
go build -o paxos213-prod .
./paxos213-prod -mode inherit -data-dir /tmp/paxos213-inherit   # 继承 + 重启读回，rc=0
./paxos213-prod -mode stale   -data-dir /tmp/paxos213-stale     # 旧编号被 409 拒绝，rc=0
./paxos213-prod -mode duel    -data-dir /tmp/paxos213-duel      # 交替抢编号，无值选定，rc=3
./paxos213-prod -mode dry-run                                    # 只打印计划，不监听不写盘，rc=0
```

关键配置为什么这样定：三节点取 `q=2`，是崩溃模型 `2f+1`（`f=1`）的最小多数派；编号从 1 起，只增不减，不是时间戳，所以两端时区不同也不影响结论；`prepare` 用 `n > promised`、`accept` 用 `n >= promised`，两个不等号分别守住「拒绝旧编号」与「同一编号可被接受」；状态文件写后 `Sync()`，保证 `promised` 与 `(an, av)` 在进程重启后仍认账。端口选高位避开常见服务；被占用时以 `rc=2` 退出并打印占用端口，换端口用 `-base-port`。

真实回显：`raw/local-production.txt`、`raw/remote-production.txt`，两端**逐字一致**（`diff` 无输出，`sha1` 同为 `aae47283c94b141f9afb6b1d4ead076724e5f509`）。

```text
模式=inherit 端口=58201-58203 多数派=2/3 状态=磁盘持久化
  P1 prepare(n=1)：承诺=3/3 继承(an=0 av="")
  P1 accept(n=1 v=A)：接受=3/3 chosen=true
  P2 prepare(n=2)：承诺=3/3 继承(an=1 av="A") → 实际提案="A"
  P2 accept(n=2 v=A)：接受=3/3 chosen=true
  进程重启后从磁盘读回状态：
    A HTTP 200 promised=2 an=2 av="A"
    B HTTP 200 promised=2 an=2 av="A"
    C HTTP 200 promised=2 an=2 av="A"

模式=stale 端口=58201-58203 多数派=2/3 状态=磁盘持久化
  P2 prepare(n=1)：承诺=0/3，拒绝明细：A=409(promised=2) B=409(promised=2) C=409(promised=2)
  P2 accept(n=1 v=B)：接受=0/3 chosen=false，拒绝明细：A=409(promised=2) B=409(promised=2) C=409(promised=2)

模式=duel 端口=58201-58203 多数派=2/3 状态=磁盘持久化
  P1 accept(n=2 v=X)：接受=0/3 chosen=false，拒绝：A=409(promised=3) B=409(promised=3) C=409(promised=3)
  P2 accept(n=3 v=Y)：接受=0/3 chosen=false，拒绝：A=409(promised=4) B=409(promised=4) C=409(promised=4)
  P1 accept(n=4 v=X)：接受=0/3 chosen=false，拒绝：A=409(promised=5) B=409(promised=5) C=409(promised=5)
  chosen=false：安全性没破，但这一轮谁也没选出来
```

退出码契约：`inherit` / `stale` / `dry-run` 为 `0`，`duel` 为 `3`（预期内没选定），缺 `-data-dir` 与端口占用为 `2`。可退：`-mode dry-run` 不监听端口、不写任何文件；每次运行结束进程即关闭全部 HTTP 服务，不留后台进程。

## 边界

- 原理版只是三节点内存演示，不含磁盘持久化和网络重传；它不是 P2c 的形式化证明，证明链在正文「继承规则」一节。
- 生产版的 acceptor 实现了 `prepare`/`accept`、多数派判定与状态持久化，但没有 learner 推送、没有 `slot`、没有选主，也没有批处理；它演示的是 Basic Paxos 这一轮决定本身，不冒充可直接上线的共识服务。
- `duel` 是一种**可达执行**：每一步都安排另一个 proposer 用更高编号插进来。只要有人停下来不再抢号，另一人的 `accept` 就会成功；它说明「不保证选出来」，不是「永远必然卡死」。
- 远程验证只通过既有 SSH 公钥连接，在 `/tmp/luban213-basicpaxos-20261213/` 下新建自有目录、编译并运行；未删除、未覆盖任何既有对象，用户提供的口令未使用、未落盘。

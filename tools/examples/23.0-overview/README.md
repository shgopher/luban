# 23.0 第 23 章概论：四种时钟的整数账

对应正文：[第 23 章 时间、顺序与因果 · 概论](../../../v2/L1-分布式原理/23-时间、顺序与因果/0-概论.md)。

## 跑法与前置

只需要 Go 1.24+，不用 Docker、数据库和第三方包（只用标准库）。程序不取系统时间、不联网、不用随机数，输出不会随机器漂。

```bash
cd tools/examples/23.0-overview
go vet ./...
go run .
```

远程 Linux 同样可跑（本机 Go 1.27.1 / macOS arm64，远程 Go 1.24.5 / Ubuntu 24.04.1 x86_64）：

```bash
ssh root@<host> 'mkdir -p /tmp/luban230-remote/raw'
scp go.mod main.go root@<host>:/tmp/luban230-remote/
ssh root@<host> 'cd /tmp/luban230-remote && GOFLAGS=-p=1 go vet ./... && GOFLAGS=-p=1 go run . | tee raw/remote.txt'
```

远程只在 `/tmp/luban230-remote/` 新建目录、同步源码并写入自己的回显；没有删除任何远程对象。用户提供的登录密码未使用、未落盘，走已配置公钥。

## 复现什么

四组账都在 `raw/local.txt` 与 `raw/remote.txt`，两端逐字一致（sha1 `723f5e44246de754d506176673237f330f2c1202`）：

```text
漂移周期 8s: epsilon=800us wait=1600us
漂移周期 64s: epsilon=6400us wait=12800us
漂移周期 300s: epsilon=30000us wait=60000us
Lamport: a=1 b=2 c=3 d=4 e1=1 e2=2 e3=3
Lamport 判定: b->c=true a||e1=true a/e3=no-cause d/e3=no-cause
向量 [1 0 0] [2 0 0] [2 1 0] [2 2 0] [0 0 1]
向量判定: b->c=true a||e=true d||e=true
HLC: (100,0)->(100,1)->(101,0) 回拨后=(101,1)
TrueTime A: [10:00:00.009200, 10:00:00.010800] 宽=1.600ms
TrueTime B: [10:00:00.011200, 10:00:00.012800]（B 读数晚 2ms）
TrueTime 判定: A.latest<B.earliest=true；只有此式成立才敢说 A 先于 B
```

手算对齐：

- **漂移**：100ppm 是每 1 秒偏 100 微秒；8 秒偏 800µs，提交等 2ε=1600µs；64 秒与 300 秒同法。
- **Lamport**：p1 的 a=1、b=2；b 带值 2 发给 p2，p2 算 `max(0,2)+1=3` 得 c=3，再本地事件得 d=4；p3 独立数出 e1=1、e2=2、e3=3。`a=1 < e3=3` 但无消息链，所以标 `no-cause`。
- **向量**：`b=[2,0,0]` 逐位 ≤ `c=[2,1,0]` 且第 1 位严格小，故 `b→c`；`a=[1,0,0]` 与 `e=[0,0,1]`、`d=[2,2,0]` 与 `e=[0,0,1]` 都有互大的分量，故并发。
- **HLC**：本地从 `(100,0)` 同毫秒加一到 `(100,1)`；墙钟到 101 得 `(101,0)`；回拨到 99 时物理分量停在上次高值 101，只把计数加一，得 `(101,1)`。
- **TrueTime**：读数 10:00:00.010、ε=800µs，区间是 `[.009200, .010800]`，宽 1.600ms；B 的读数晚 2ms，区间 `[.011200, .012800]`，A.latest < B.earliest 成立，所以 A 先于 B 可证。若两区间重叠，程序会给出 false，对应「不知道」。

## 边界

这是概论的整数账，不是生产配置。真实组件版本、失败路径和回滚分散在 23.1–23.6 各节的示例目录；本目录不替代它们。

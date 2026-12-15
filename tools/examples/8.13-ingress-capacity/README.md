# 8.13 入口容量工程：原理版与生产版

对应：[8.13 入口容量工程](../../../v2/L0-运行时底座/8-网络/8.13-入口容量工程.md)

两层演示各自独立可跑。原理版把原稿的 Python 容量模型改写成 Go，用四组固定输入算「三笔账」取最紧的一笔；生产版在真实 Ubuntu 上先跑出健康基线，再复现「accept 队列满、CPU 却 0%」的建连失败，附 fd 打满与 conntrack 水位两个只读/可控信号。

## 原理版：三笔账算机器数

前置：Go 1.22+，不需要 root、不需要外部服务。

```bash
cd principle && go run . && go vet ./...
```

真实输出见 [`principle/raw-local.txt`](principle/raw-local.txt)（Go 1.27.1 / macOS）与 [`principle/raw-linux.txt`](principle/raw-linux.txt)（Go 1.24.5 / Ubuntu），两端逐字一致：

```text
小包纯转发：PPS 账 5.00 台 / 连接账 0.25 台 / L7 账 0.00 台 → 5 台（卡在PPS）
HTTPS 十万 QPS：PPS 账 0.50 台 / 连接账 0.50 台 / L7 账 1.00 台 → 1 台（卡在L7）
长连接推送：PPS 账 0.25 台 / 连接账 4.00 台 / L7 账 0.00 台 → 4 台（卡在连接）
DPDK 大包转发：PPS 账 5.00 台 / 连接账 0.50 台 / L7 账 0.00 台 → 5 台（卡在PPS）
```

手算：8 核内核 PPS 上限 = 1.5M × 8 = 12M pps；小包账 60M/12M = 5 台。连接账按 25 万/GB × 16 GB = 400 万/台；长连接 1600 万/400 万 = 4 台。L7 按 12.5k × 8 = 10 万 qps/台；HTTPS 十万 QPS = 1 台。四个常量是保守量级，采购前换成自己的实测值。

## 生产版：Ubuntu 上复现「CPU 0%，连接却连不上」

前置：Ubuntu 24.04.1 / 内核 6.8.0-48-generic、Go 1.24.5、iproute2 的 `ss` 与 `nstat`。实验只改**本进程自己 listen 的 backlog** 和**子进程 shell 的 `ulimit -n`**，不改宿主 sysctl、不动别人的端口；端口 48013–48015 为本脚本专用，避开历史实验占用的 180xx/280xx。

在自建目录里跑：

```bash
cd /root/luban813-verify-20261214/production
bash run.sh
```

原始回显在 [`production/raw/`](production/raw/)：

| 文件 | 测了什么 | 真实结果 |
|---|---|---|
| `env.txt` | 版本与只读水位 | Ubuntu 24.04.1 / 内核 6.8.0-48 / Go 1.24.5；somaxconn=4096、syncookies=1；`ulimit -Sn=1024`；conntrack count=348 / max=131072 |
| `healthy.txt` | backlog=256 且 accept，40 并发 | `ok=40 fail=0`，45 ms |
| `symptom.txt` | backlog=1 且不 accept，40 并发 | 服务端 `TIME 00:00:00 0.0`（CPU 0%）；`ok=2 fail=38`，38 条 `i/o timeout`；`ss` Recv-Q=2 / backlog=1；`TcpExtListenOverflows` 795→833（+38） |
| `fd-limit.txt` | fd 打满对照 | `ulimit -n 32` 时开到第 28 个文件 `too many open files`；默认 1024 时 64 个全开 |

两条失败路径（accept 队列溢出、fd 打满）与一条可退路径（kill 自建 server 后 48014 监听数回到 0）都有命令与回显。conntrack 是只读观测：count/max 从 `/proc/sys/net/netfilter/nf_conntrack_*` 直接读，没有去打满它（打满会影响这台共享机器上的其它负载）。

生产版数字来自一台共享的 1 核机器：`top` 的整体 CPU 行会被其它负载干扰，所以「CPU 闲」用**服务端进程自己的 `%CPU 0.0 / TIME 00:00:00`** 作证，不用整机快照。

远程只在自建目录 `/root/luban813-verify-20261214/` 写入并运行过；脚本只 kill 自己启动的 server 进程，没有删除远程任何既有文件、目录、容器或数据，宿主 sysctl 与防火墙未改动。SSH 使用公钥认证，用户提供的口令未使用、未落盘。

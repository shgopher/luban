# 8.20 SDN 与网络 QoS：示例区

对应节：[8.20 SDN 与网络 QoS：控制面集中之后](../../../v2/L0-运行时底座/8-网络/8.20-SDN与网络QoS.md)。

## 跑法

原理版（不依赖任何组件，固定输入）：

```bash
cd tools/examples/8.20-sdn-qos/principle
go run main.go
```

生产版（Linux，需 root；用真实 `tc`/iproute2 建 veth + netns，只操作自建资源，退出全回收）：

```bash
cd tools/examples/8.20-sdn-qos/production
bash run.sh
```

前置：`go`、`tc`（iproute2）、`ip`、`ping` 在 PATH 中，且能建网络命名空间。脚本用自建的 `v820a`/`v820b`/`ns820` 与 TEST-NET 网段 `192.0.2.0/24`，`trap` 在退出时删除它们；不修改任何既有网桥、路由或规则。本地 macOS 没有 `tc`/netns，生产版在远程 Ubuntu 上跑。

## 环境

| 环境 | Go | OS | 用途 |
|---|---|---|---|
| 本机 | go1.27.1 darwin/arm64 | macOS | 原理版 |
| 远程 | go1.24.5 linux/amd64 | Ubuntu 24.04.1 LTS，内核 6.8.0-48，iproute2-6.1.0 | 原理版 + 生产版 |

远程只在自建目录 `/root/luban-820-verify-20261215/` 写文件；登录用公钥，用户提供的口令未使用、未落盘；没有删除远程任何既有内容（验证前后 `luban06br`、`luban80v0` 等既有网桥均保持原状）。

## 真实回显

- `raw/local-principle.txt`、`raw/remote-principle.txt`：本机 go1.27.1 与远程 go1.24.5 输出逐字一致，sha1 `39f7d422…`。
- `raw/remote-production.txt`：远程 Ubuntu 上 `bash run.sh` 的完整回显，含建树、分流计数、两条失败路径与可退。

关键判据行：

```text
pkt=10.0.0.5:80          action=enqueue:1:10      ← 精确规则命中，优先级 10
pkt=10.0.0.9:443         action=enqueue:1:11      ← 网段规则命中，优先级 5
pkt=8.8.8.8:53           action=drop              ← 都不匹配，默认丢弃
三流都满   root=100 → A= 30 B= 10 C= 60           ← rate 之和=根
B 空闲     root=100 → A= 30 B=  0 C= 70           ← B 的 10 借给 rate 最大的 C
A、B 空闲  root=100 → A=  0 B=  0 C=100           ← ceil=100 封顶，借不超上限
root80超卖 root= 80 → A= 24 B=  8 C= 48           ← 承诺超过根，按比例缩水

class htb 1:10 ... rate 30Kbit ceil 100Kbit        ← 生产版真实 HTB 树
1:10 Sent 1960 20                                  ← 20 个目的 IP 匹配的包进 1:10
1:12 Sent 432 6                                    ← 未匹配的进默认 1:12
class htb 1:13 ... rate 800Kbit                    ← 失败路径一：100kbps 实际是 800Kbit
police ... rate 8Kbit burst 200b action drop       ← 失败路径二：入向只能丢
40 packets transmitted, 13 received, 67.5% packet loss
Sent 3360 bytes 40 pkts (dropped 27, overlimits 27)
```

## 浮动说明

- 生产版 ping 的丢包数（示例中 dropped 27）随调度波动，25–30 都属正常；稳定判据是「入向 police 产生 dropped>0 且 overlimits>0」，不是具体数字。
- `tc class show` 的 `quantum small` 警告与 `burst 1599b/1600b` 是 r2q 与速率换算的结果，不影响 rate/ceil 判据；脚本已用 `r2q 1000` 抑制大部分警告。
- 原理版是教学简化模型：真实 HTB 按 quantum 加权轮转借带宽，这里按 rate 从大到小逐个借，便于手算；「先保 rate、再借到 ceil、超卖按比例缩水」的方向一致。

# 11.11 网络包的内核路径与丢包定位：可复跑实验与归档回显

本目录对应 [11.11 网络包的内核路径与丢包定位](../../../v2/L0-运行时底座/11-操作系统与内核基础/11.11-网络包内核路径与丢包定位.md)。

- `main.go`：原理版，纯 Go 整数账，不读 `/proc`、不依赖网卡；`go run main.go` 即可跑。
- `local-principle.txt` / `remote-principle.txt`：本机 Go 1.27.1（darwin/arm64）与远程 Go 1.24.5（linux/amd64）的真实 stdout，逐字一致，sha1 均为 `adea376bec2fdb2300a937cdcd2870d98d45b5ac`。
- `overflow.go`：生产版辅助程序，`-mode server` 用 `syscall.Listen(fd, 1)` 起 accept 队列长度为 1 的监听且不 accept；`-mode client` 连续建连 60 次，用来让 `TcpExtListenOverflows` 真实增长。
- `prod.sh`：生产版复跑脚本。所有 `tc` / `iptables` 操作都在远程自建的网络命名空间 `luban111ns` 内，宿主默认命名空间未被改动。
- `raw-rerun-20261214.txt`：**本轮权威回显**，2026-12-14 复审当天在同一台服务器重跑 `prod.sh` 的完整原始输出，正文生产版数字逐字取自它；末尾附坏 sysctl 值、vCPU 数与原理版 stdout sha1 三项补充核验。
- `raw.txt`：更早一次实测的完整回显，sha1 `a531ac52e3e51af2895b7e85da226794e8a8b4d7`。两份回显的 netem 丢包比例、`softnet_stat` 处理包数与 `TcpExtListenOverflows` 起点会随运行漂移；正文只引用判据（dropped 从 0 变非 0、计数器差值 55、0% 回退），不把漂移量当结论。

## 环境

| 端 | 系统 | Go | 说明 |
|---|---|---|---|
| 本机 | macOS 24.6.0（darwin/arm64） | go1.27.1 | 原理版已跑 |
| 远程 | Ubuntu 24.04.1 LTS，内核 6.8.0-48-generic，1 vCPU | go1.24.5 | 原理版 + 生产版均已跑 |

远程其他钉死版本：`tc utility, iproute2-6.1.0, libbpf 1.3.0`、`iptables v1.8.10 (nf_tables)`、`tcpdump version 4.99.4 / libpcap 1.10.4`。

## 原理版

```sh
cd tools/examples/11.11-drop-localization
go run main.go | tee local-principle.txt
```

10 个固定观察值的包：2 号停在链路层、4 号停在 ring、6 和 9 号被 netfilter DROP、7 号被 accept 队列溢出丢、10 号留在应用接收队列、其余 4 个被应用读到。输出两笔账：`10 = 1+1+2+1+1+4`（全部包），`8 = 2+1+1+4`（摄像头能看到的包）。

本机真实回显：

```text
入网卡 10
tcpdump 可见 8
① 链路丢 1 ② ring 丢 1
④ netfilter 丢 2 ⑤ accept 队列丢 1 ⑥ 应用未读 1
应用读到 4
对账 10 = 1+1+2+1+1+4
可见 8 = 2+1+1+4
```

远程复跑命令（在远程机器自建目录内）：

```sh
mkdir -p /tmp/luban111-verify-20261214
scp main.go root@<server>:/tmp/luban111-verify-20261214/main.go
cd /tmp/luban111-verify-20261214 && go run main.go
```

远程 `go run` 会在 stderr 打印 `go: warning: ignoring go.mod in system temp root /tmp`；stdout 与本机逐字一致，sha1 相同。

## 生产版

生产版三条真实路径，命令与回显都在正文的「生产版」H2 里，本轮权威原始输出见 `raw-rerun-20261214.txt`：

1. `tc qdisc add dev lo root netem loss 30%`：`ping -c 20` 有 70% 丢包，`tc -s qdisc` 的 dropped=14，而 `ip -s link show lo` 的 dropped 仍是 0；重复 add 返回 exit 2；`tc qdisc del dev lo root` 回到 0% 丢包。
2. `iptables -I INPUT -i lo -p icmp --icmp-type echo-request -j DROP -m comment --comment luban111`：`ping -c 5` 全丢，`iptables -nvL INPUT` 的 DROP 规则 `pkts=5`，同时 `tcpdump -i lo` 抓到 5 个 echo request —— 抓包证明包到过摄像头，计数器证明它死在 INPUT；`-p bogus` 返回 exit 2；按原规则删除后 ping 恢复 0% 丢包。
3. `overflow.go` 的 server 端 `listen(1)` 且不 accept，client 端 60 次建连：`connect_ok 2 connect_fail 58`，`TcpExtListenOverflows` 从 58 涨到 113（差值 55，与前一次归档 3→58 的差值一致）。

复跑方式（远程）：

```sh
# 一次性准备：只在自建目录写文件，只在自建 netns 里改规则
ip netns add luban111ns
ip netns exec luban111ns ip link set lo up
scp prod.sh overflow.go root@<server>:/tmp/luban111-verify-20261214/
bash /tmp/luban111-verify-20261214/prod.sh
```

## 浮动说明与边界

- netem 是随机丢包，`loss 30%` 不保证恰好丢 30%；本轮 `ping -c 20` 实测 70%（前一次归档为 45%）。判据是「从 0% 变成非 0%、`tc` dropped 增长、网卡 dropped 仍为 0」，不是某个固定百分比。
- `tc -s qdisc` 的 `Sent … pkt (dropped …)` 计的是经过 qdisc 的包，与 `ping` 的 `packets transmitted` 口径不同；回环设备上请求与响应都可能过 qdisc，两者不需要相等。
- `tcpdump` 的 `10 packets received by filter` 是回环设备的收发两份拷贝，`5 packets captured` 对应 `-c 5`，不要拿这两个数相减判断丢包。
- `TcpExtListenOverflows` 是单调递增的累计值；正文引用的是 58→113 的差值 55（前一次归档 3→58 也是差值 55），绝对值随机器历史变化。
- `nstat -az` 的第二列是速率，空闲时长期为 0.0；判断丢包看第一列的差值。
- 远程没有复现 conntrack 表满、物理网卡 errors/overruns、NUMA/多队列中断分布；这些在正文里明确标为原案例（2018 年 Ubuntu 18.04，2 CPU）或未验证，不把旧数字冒充本次实测。

## 可退

- `tc qdisc del dev lo root`：回到 `qdisc noqueue 0: root`，本次已执行并验证 ping 恢复 0% 丢包。
- `iptables -D INPUT -i lo -p icmp --icmp-type echo-request -j DROP -m comment --comment luban111`：删掉本次自建规则，本次已执行并验证 ping 恢复。
- 网络命名空间 `luban111ns` 保留在远程，未删除任何远程既有内容；不需要时由用户决定是否清理。

# 8.1 三次握手：原理版与生产版

对应：[8.1 TCP/IP 与三次握手](../../../v2/L0-运行时底座/8-网络/8.1-TCP-IP与三次握手.md)

两层演示各自独立可跑：原理版不依赖任何真实服务，生产版不依赖原理版的代码。两层共用同一组序号（`x`、`y`）和同一套「确认号 = 期望收到的下一个字节」口径。

## 原理版：三次握手的序号账

前置：Go 1.22+（`go.mod` 钉 `go 1.22`），不需要网络、不需要 root。

```bash
cd principle && go run .
```

真实输出见 [`raw.txt`](raw.txt)。给定 `x=1000`、`y=5000`，程序算出：

- SYN 的 `seq=1000`；SYN+ACK 的 `ack=1001`，`seq=5000`；第三个 ACK 的 `ack=5001`；
- 以太网 `MSS = 1500 − 20 − 20 = 1460`，带 12 字节时间戳选项后可用载荷 `1448`；
- 短连接协议开销按链路 RTT × 3 外推：0.5/2/30/180 ms → 1.5/6/90/540 ms。

本机 Go 1.27.1（darwin/arm64）与远程 Go 1.24.5（linux/amd64）的确定性输出逐字一致，sha1 均为 `87976dfb4737bd05aeccb30fff9d630831da6ccf`。

`timing/main.go` 单独测回环上的建连与 echo 耗时：本机为 `握手平均 102.735µs，echo 平均 61.862µs，倍数 1.66`，远程为 `握手平均 220.109µs，echo 平均 181.472µs，倍数 1.21`。**这两个数会漂**，倍数在两次运行里从 0.52 到 1.89 都出现过，所以不参与双端对拍，正文只把它们当「建连多付一次往返 + 内核建 socket 的开销」的定性证据。

## 生产版：Ubuntu 真机抓包、队列溢出与失败路径

前置：Linux（示例在 Ubuntu 24.04.1 / 内核 6.8.0-48-generic 跑过）、Go 1.24.5、`ss`（iproute2 6.1.0）、`tcpdump` 4.99.4、`nstat`。需要 `tcpdump` 的根权限，其余命令普通用户也能跑。端口取 48081/48082，避开这台机器上历史遗留的监听；换环境前先用 `ss -lnt` 确认端口空闲。

```bash
# 在自建目录里跑；只写本目录，只 kill 自己启动的进程
cd /root/luban81-verify-20261214/8.1-three-way-handshake
bash production/run.sh
```

原始回显在 [`production/raw/`](production/raw/)，逐项对应：

| 文件 | 测了什么 | 真实结果 |
|---|---|---|
| `env.txt` | 版本与环境 | Ubuntu 24.04.1；`tcp_syn_retries=6`、`syncookies=1`、`somaxconn=4096`、`tcp_max_syn_backlog=128`（只读，未改） |
| `handshake.txt` | `tcpdump -i lo -nn -S` 抓三个包 | SYN `seq=3682480961` → SYN+ACK `ack=3682480962`（=x+1）、`seq=1204549918` → ACK `ack=1204549919`（=y+1） |
| `queue-ss-during.txt` | `ss -lnt` 看队列 | `Recv-Q 2 / Send-Q 1`：应用不 `accept()` 时队列堵在内核 |
| `queue-flood.txt` + `queue-after.txt` | 20 个并发连接 | `ok=2 fail=18`；`TcpExtListenOverflows` 676→712、`TcpExtListenDrops` 681→717 |
| `syn-client.txt` + `syn-nstat-*.txt` | 连不可路由地址 | `i/o timeout elapsed=3.056s`；`TcpExtTCPSynRetrans` 118795→118797 |
| `refused.txt` / `udp.txt` | 两条失败路径 | TCP 得到 `connection refused`（RST）；UDP 第二次读得到 `connection refused`（ICMP 端口不可达在回环上的表现） |

注意：抓包里的 MSS 是 `65495`，这是回环接口的 MTU 算出来的，不是以太网的 1460；两者都满足 `MSS = MTU − IP 头 − TCP 头`。

远程只在自建目录 `/root/luban81-verify-20261214/` 和 `/tmp/luban81-verify-20261214/` 写入并运行过；没有删除远程任何既有文件、目录、容器或数据，也没有改动任何 sysctl 或防火墙规则。SSH 使用公钥认证，用户提供的口令未使用、未落盘。

# 43.11 MQTT 与海量连接 · 示例区

对应 [43.11 MQTT 与海量连接](../../../v2/L4-组件与技术/43-消息队列/43.11-MQTT与海量连接.md)。

环境（实测时）：macOS 15.6 / Apple M1 / 8 GB 内存 / Go 1.27.1 / Docker Desktop 29.9.2（虚拟机 8 核 3.8 GB）/ EMQX 5.8.4 / paho.mqtt.golang v1.5.0 / Linux 压测端 alpine 3.20。

## 跑法

每一层的命令都在对应目录里，全部按"先前置、再命令、后真实输出"排列。

| 脚本 | 前置 | 命令 | 输出 |
|---|---|---|---|
| 报文编解码 | 无（不需要 broker） | `cd principle/packet && go run .` | `principle/raw-packet.txt` |
| 单连接内存成本 | 无 | `cd principle/conns && go run .`（macOS fd 上限决定 N=4000） | `principle/raw-conns.txt` |
| QoS / 会话 / 离线队列 | Docker、`-p 1883:1883` 可用 | `./run-mqtt.sh` | `raw-emqx.txt` |
| 容量曲线 | Docker、host 网络 | `./run-capacity.sh 100000 800 200 300` | `raw-capacity.txt` |
| 重连风暴（不限速） | Docker、host 网络 | `./run-storm.sh 0` | `raw-storm-norr.txt` |
| 重连风暴（限速 500/s） | 同上 | `./run-storm.sh 500` | `raw-storm-limited.txt` |

镜像都走 `docker.m.daocloud.io` 前缀，因为本机直连 Docker Hub 不通；换网络环境时把前缀去掉即可。

## 代码结构

```
principle/packet/     报文编解码 + 1000 条对拍（40 行核心，零依赖）
principle/conns/      4000 条 TCP 长连接的堆/栈/Sys 实测
production/pubsub/    paho 客户端：QoS 0/1/2、clean session 开关、收发计数
production/load/      轻量接入压测器：CONNECT/CONNACK + PINGREQ，多源 IP，建连/重连分别限速
```

`production/load` 为什么不用 paho：paho 每个客户端起若干 goroutine 和定时器，十万个客户端先把压测机压死。这个工具一条连接只占一个 goroutine + 一个 8 字节读缓冲，压的是 broker 的账。

## 数字会漂 / 不会漂

会漂（随机器和负载）：

- QoS 单条确认耗时（本机回环；不同负载下 p50 从 187µs 到 251µs 都出现过）
- 建连速率（1.2–1.8 万条/秒）
- `Sys` 那一列（含未归还的内存页，同一份代码两遍能差 1 KB/条）
- broker 每连接内存（9.8–10.8 KB/条，Erlang 分配器的整页分配导致）

不会漂（由协议和配置决定）：

- 报文字节：CONNECT 22、PUBLISH QoS1 29
- 会话补发：clean=false 3 条 / clean=true 0 条
- 离线队列上限：1500 条发进去，补发 1000 条，留下 `m#0`–`m#999`
- 原理版单连接成本：堆 1.09 KB、栈 2.02 KB

## 已知边界（别把这些数字当成产品规格）

- 容量曲线停在 6.5 万，是本机（宿主 8 GB / 虚拟机 3.8 GB）的上限，不是 EMQX 的上限。十万连接需要 16 GB 以上的 Linux 主机，脚本不用改，只改 `-n`。
- 压测端走回环：内核 socket 缓冲会占掉可观内存，所以 `run-capacity.sh` 里先把 `tcp_rmem/tcp_wmem` 调小；不调的话 7 万条左右整台虚拟机就 OOM。
- 单源 IP 会先撞端口墙（默认 `ip_local_port_range` 只有 1 万个端口），压测器默认 `-srcip 4`。
- 走 `-p` 端口映射时，宿主侧代理会先把上限压到 2.8 万条左右（macOS `kern.maxfiles` 30,720）；大容量实验一律用 host 网络。

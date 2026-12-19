# 66.4-media：音视频信令与媒体传输

[66.4 音视频信令与媒体传输](../../../v2/L4-组件与技术/66-即时通信与音视频/66.4-音视频信令与媒体传输.md) 的配套代码。两层演示各自独立可跑：

- `code/principle/signal/main.go`：原理版信令状态机，纯 Go 标准库，验证 `call_id` 幂等、抢答 CAS、旧 `seq` 丢弃、振铃超时。
- `code/expD/main.go`：原理版带宽账，纯 Go 标准库，输出 P2P/SFU/MCU 流量与成本表。
- `code/expA`、`code/expC`、`code/turnserver`：生产版，使用真实 `pion/webrtc`、`pion/turn` 组件做建连、TURN 中继与弱网注入实验。

## 跑法

### 1. 原理版（不依赖 Docker、不依赖网络）

```bash
cd tools/examples/66.4-media/code
go run ./principle/signal   # 输出见 raw/principle-signal.txt
go run ./expD               # 输出见 raw/expD-bandwidth.txt
```

### 2. 生产版（Docker 内实测）

本次实测环境（`raw/00-env.txt`）：远程 Ubuntu 24.04.1 LTS（1 核 / 1968MB）、Docker 29.10.2、容器镜像 `golang:1.27.1-bookworm`（Go 1.27.1）。依赖版本在 `code/go.mod` 中钉死：`pion/webrtc/v4 v4.2.27`、`pion/turn/v4 v4.1.4`、`pion/ice/v4 v4.4.9`。

```bash
cd tools/examples/66.4-media
docker run -d --name luban664 --network host \
  -v "$PWD/code":/w/code -w /w/code golang:1.27.1-bookworm sleep infinity
docker exec luban664 sh -c 'cd /w/code && go mod download && \
  go build -o s664-turnserver ./turnserver && go build -o s664-expA ./expA && \
  go build -o s664-expC ./expC && go build -o s664-expD ./expD'

# A) host 直连（回环）
docker exec luban664 sh -c 'cd /w/code && ./s664-expA -mode=host -iface=loopback -pings=1000'

# B) 启动 TURN（UDP/TCP 双栈）并强制 relay
docker exec -d luban664 sh -c 'cd /w/code && ./s664-turnserver -port 13478 \
  -realm luban.local -user luban -pass lubanpass -relay-min 13510 -relay-max 13520'
docker exec luban664 sh -c 'cd /w/code && ./s664-expA -mode=relay-udp -iface=loopback -relaywait=0 -pings=1000'

# C) 弱网注入（400 个样本；另有 -loss / -delay / -nack 组合）
docker exec luban664 sh -c 'cd /w/code && ./s664-expC -loss=0.05 -nack=true -n=400 -dcpings=100'
```

## 目录与原始输出

| 文件 | 内容 |
|---|---|
| `code/principle/signal/main.go` | 原理版信令状态机 |
| `code/expD/main.go` | 原理版带宽账 |
| `code/expA/main.go` | 两个 PeerConnection：host / relay-udp / relay-tcp，含 ICE/DTLS 时间线 |
| `code/expC/main.go` | 丢包/时延/NACK 注入与统计 |
| `code/turnserver/main.go` | 基于 pion/turn 的演示 TURN 服务端 |
| `raw/principle-signal.txt`、`raw/expD-bandwidth.txt` | 原理版真实输出 |
| `raw/expA-*.txt/.json` | 生产版建连时间线、选中的 candidate pair、RTT 统计 |
| `raw/expA-fail-no-turn.txt`、`raw/expA-fail-udp-vs-tcponly.txt` | 两条失败路径（20s 超时，退出码 3，客户端无显式报错） |
| `raw/expC-*.txt/.json` | 弱网矩阵（基线 / 5% / 20% / 50ms 时延 × NACK 开关） |
| `raw/turnserver-udp.log`、`raw/turnserver-tcp.log` | TURN 认证与 allocation 日志 |

## 会漂的数

- 建连时间（`create_offer` / `ice_connected_a` / `connected_a`）受单核容器 CPU 调度影响，本次并发任务多，轮1 出现过 166ms 的调度停顿；要看阶段相对关系，不要拿绝对值当 SLA。
- RTT 的 P99 受调度抖动影响明显（回环 P50 约 0.08ms，P99 可到 3–9ms）。
- 中继端口在 13510–13520 段随机分配，日志里的端口号每次不同。
- 弱网注入用伪随机数种子固定参数（见 `expC/main.go`），但丢包落点与调度会变，丢弃个数略有差异。
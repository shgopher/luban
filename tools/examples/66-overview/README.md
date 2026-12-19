# 66-overview：即时通信与音视频 · 六笔账

对应节：[第 66 章 即时通信与音视频 · 概论](../../../v2/L4-组件与技术/66-即时通信与音视频/0-概论.md)。

这个小程序只用 Go 标准库，把 66.1–66.6 每一节「原理版」的同一组输入搬进一个程序，每节一行输出。它不连 MySQL、Redis、TURN / SFU、ffmpeg、nginx，也不替代各节自己的原理版与生产版；它只负责让「概论里的六行数字」在任何一台有 Go 1.27.1 的机器上都能一模一样地跑出来。

## 跑法

前置：Go 1.27.1。不读文件、不联网、不取系统时间、不用随机数，输入全部写死在 `main.go` 里，每次输出逐字节一致。

```bash
cd tools/examples/66-overview
gofmt -l .            # 无输出
go vet main.go
go run main.go
```

本次验证在远程 Ubuntu 服务器的 Docker 里完成（`--rm` 跑完即删、`--network none` 不联网），钉死镜像 `golang:1.27.1-bookworm`：

```bash
docker run --rm --network none -v /tmp/luban66-overview:/w -w /w \
  -e GOCACHE=/w/gocache -e GOFLAGS=-mod=mod golang:1.27.1-bookworm \
  sh -c 'gofmt -w main.go; echo GOFMT_LINES=$(gofmt -l main.go | wc -l); go vet main.go && echo VET_OK; go run main.go; echo GO_RUN_RC=$?'
```

远程环境：`Ubuntu 24.04`（内核 `6.8.0-48-generic`，共享 1 vCPU），`Docker version 29.10.2`，容器内 `go version go1.27.1 linux/amd64`。原始回显见 [raw/docker-run-2026-12-18.log](raw/docker-run-2026-12-18.log)：`GOFMT_LINES=0`、`VET_OK`、`GO_RUN_RC=0`。

## 真实输出

```text
第 66 章 即时通信与音视频 · 六笔账（与 66.1–66.6 每节的原理版同一组输入）

[1]  10 条消息查共享路由表 lookups=1,1,2,2,2,2,2,2,2,2，u1 迁到 gw2 失效后 next→gw2 lookups=3（无缓存要查 11 次）；每连接 Go 堆 4KB=29,405 B、64KB=159,697 B（5.4 倍），10 万连接 2.74 GiB→14.87 GiB
[2]  first=m-1/1 resend=m-1/1 next=m-2/2 seq=2 rows=2；到达 2→cursor=0、到达 1→cursor=2、到达 3→cursor=3（缺口没补上游标不跳）
[3]  d_phone 游标 2→2→4→5、d_pad 游标 2→2→5；已读上报 4 后回退的 2 被 max 合并，read_seq=4→4；全量 14,979,131 B，1h 增量 424,866 B（236 B/条，35.3×），分界 63,461 条≈35.3h，72h 129,600 条 30,904,066 B=206.31% → 应改走全量快照
[4]  信令 10 条→2 通（c_1=ENDED(hangup, answered_by=dev-A)、c_2=ENDED(ring_timeout)），重复 answer 409、旧 seq 丢弃；1080p@3Mbps：9 人 SFU 入口 27/出口 216/合计 243 Mbps（1v1 出口 6 的 36.0×，合计 12 的 20.2×，68.04 元/h），MCU 出口 27/合计 54 Mbps（8.50 元/h），P2P 4 人每人上行 9 Mbps
[5]  4 成员×3 消息：W=21 条命令/15 条记录、H=9/3、R=3/3；重放 m2 后 u1 收件箱 3→3 条（幂等）；上线补齐读放大 3x（W 4 次 vs R 12 次）；N*=0.4/(10×17µs)≈2353→保守取 2000 人
[6]  g1 2s GOP：6 片 min=2.000 max=2.000 均值=2.000 标准差=0.000 TARGET=2；g2 1s GOP：6 片 min=2.000 max=2.000 均值=2.000 标准差=0.000 TARGET=2；g3 1.5s GOP：6 片 min=1.500 max=3.000 均值=2.000 标准差=0.707 TARGET=3；g4 抖动源：6 片 min=0.167 max=3.767 均值=2.000 标准差=1.192 TARGET=4

六行都来自同一套输入：把它们连起来读，就是从「连接怎么找到人」到「画面怎么按时送到观众眼前」的一条即时通信与音视频链路。
```

## 每行对应哪一节

| 行 | 对应节 | 同源输入 | 单独复算 |
|---|---|---|---|
| `[1]` | [66.1 长连接网关](../../../v2/L4-组件与技术/66-即时通信与音视频/66.1-长连接网关.md) | 10 条消息、`gw1/gw2` 路由表、`u1` 迁移；4KB / 64KB 读写缓冲、10 万连接 | `tools/examples/66.1-gateway/principle/main.go` |
| `[2]` | [66.2 消息可靠投递与离线](../../../v2/L4-组件与技术/66-即时通信与音视频/66.2-消息可靠投递与离线.md) | `cmid-1` 重发一次、`cmid-2` 新消息；到达顺序 2、1、3 | `tools/examples/66.2-delivery/principle/main.go` |
| `[3]` | [66.3 多端同步](../../../v2/L4-组件与技术/66-即时通信与音视频/66.3-多端同步.md) | 手机 4 页乱序缺 1 条、平板 3 页、乱序已读 2 在 4 之后到达；10,000 条 × 20 会话、0.5 条/秒 | `tools/examples/66.3-sync/code/principle/main.go` |
| `[4]` | [66.4 音视频信令与媒体传输](../../../v2/L4-组件与技术/66-即时通信与音视频/66.4-音视频信令与媒体传输.md) | 10 条信令（重复 invite/answer、迟到旧 seq、振铃超时）；1080p@3Mbps、N=9 / 2 / 4，0.70 元/GB | `tools/examples/66.4-media/code/expA/main.go`、`expD/main.go` |
| `[5]` | [66.5 群聊与消息扩散](../../../v2/L4-组件与技术/66-即时通信与音视频/66.5-群聊与消息扩散.md) | 4 成员 × 3 消息、在线 2/3/1、m2 重放；上线补齐；m=10 条/秒、c=17µs | `tools/examples/66.5-group/principle/main.go` |
| `[6]` | [66.6 流媒体处理](../../../v2/L4-组件与技术/66-即时通信与音视频/66.6-流媒体处理.md) | g1 2s GOP、g2 1s GOP、g3 1.5s GOP、g4 抖动源，目标切片 2s、12 秒源 | `tools/examples/66.6-hls/principle/main.go` |

改任一节的输入或公式，这里就应当对不上；对不上以该节原理版的原始回显为准，并回头改概论。
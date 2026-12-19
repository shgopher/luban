# 69-overview：物联网 · 五笔账

对应节：[第 69 章 物联网 · 概论](../../../v2/L4-组件与技术/69-物联网/0-概论.md)。

这个小程序只用 Go 标准库，把 69.0–69.5 每一节「原理版」的同一组输入搬进一个程序，每节一行输出。它不连 broker、数据库、nginx 或任何真实设备，也不替代各节自己的原理版与生产版；它只负责让「概论里的五行数字」在任何一台有 Go 1.24 的机器上都能一模一样地跑出来。

## 跑法

前置：Go 1.24 及以上。不读文件、不联网、不取系统时间、不用随机数，输入全部写死在 `main.go` 里，每次输出逐字节一致。

```bash
cd tools/examples/69-overview
gofmt -l .            # 无输出
go vet ./...
go run .
```

本次验证在远程 Ubuntu 24.04.1 LTS 服务器的 Docker 里完成（`--rm` 跑完即删、`--network none` 不联网），钉死镜像 `golang:1.24.5-alpine`：

```bash
docker run --rm --network none -v /tmp/luban69overview-20261218:/w -w /w \
  -e GOCACHE=/w/gocache golang:1.24.5-alpine \
  sh -c 'gofmt -w main.go; echo GOFMT_LINES=$(gofmt -l main.go | wc -l); go vet ./... && echo VET_OK; go run .; echo GO_RUN_RC=$?'
```

远程环境：`Ubuntu 24.04.1 LTS`（内核 `6.8.0-48-generic`，共享 1 vCPU），`Docker version 29.10.2`，容器内 `go version go1.24.5 linux/amd64`。原始回显见 [raw/docker-run-2026-12-18.log](raw/docker-run-2026-12-18.log)：`GOFMT_LINES=0`、`VET_OK`、`GO_RUN_RC=0`。

## 真实输出

```text
第 69 章 物联网 · 五笔账（与 69.0–69.5 每节的原理版同一组输入）

[1]  接入：离线 2 条 qos1 命令 + 1 条 qos0 保留 → 重连后 gw-persist 补发 2 + 保留 1（共 3 条）、gw-clean 0 + 保留 1（共 1 条）、gw-q0 0 + 保留 1（共 1 条）；qos2 发布遇订阅 0/1/2 → 取小 qos0/qos1/qos2
[2]  影子：写 desired(power=true,target_temp=26) → version=1 delta=[power=true,target_temp=26]；设备上报 power=true,current_temp=23.5 → delta=[target_temp=26]；拿旧 version=1 再写 → 版本冲突：期望 1，实际 2
[3]  消息：100 万设备 30s 上报=33333 条/s（28.8 亿点/天）；裸连接 886 B×100 万=886 MB（845.0 MiB，不含 TLS 与会话）；全量群控 1,000,000 条投递，按 20 万条/s 预算每分钟最多 12 次；fan-out 50：2,000 条入站→100,000 条投递（50×，405ms）；上行合并 1,000 条 54000 B→1 条 18464 B（34.2%，省 65.8%）；共享订阅 8 条命令→网关 4/4
[4]  断网续传：fsync 21.2 ms/条 vs 页缓存 26.0 µs/条 → 815×（逐条约 47 条/s）；1000 条组提交 21.2 ms + 1000×26.0 µs = 47.2 ms → 约 21186 条/s；断网 3 天：500 条/s × WAL 约 319 B/条 × 259200 s = 41.3 GB（SQLite 约 274 B/条 → 35.6 GB，省 13.9%）
[5]  OTA：30 MB=240000 kbit，NB-IoT 100 kbps→2400 s(40.0 min)、10 kbps→24000 s(6.67 h)；首批 1 万×1%=100 台、100 万×0.1%=1000 台；A/B 试启动失败 2 次 → active=A version=2.2.9，再升级成功 active=B version=2.3.0；改 1 字节 SHA256 6b1d4bfe→ff77dd78 不一致=false

五行都来自同一套输入：从设备能不能连上、离线时命令算不算数，到消息放大、断网落盘与固件回滚，连成一条物联网业务链路。
```


## 每行对应哪一节

| 行 | 对应节 | 同源输入 | 单独复算 |
|---|---|---|---|
| `[1]` | [69.0 MQTT 上手](../../../v2/L4-组件与技术/69-物联网/69.0-MQTT上手.md)、[69.1 设备接入与协议](../../../v2/L4-组件与技术/69-物联网/69.1-设备接入与协议.md) | gw-persist / gw-clean / gw-q0 三台离线设备；cmd-a、cmd-b 两条 qos1 命令；dev/3003/state 的 qos0 保留消息；qos2 发布遇订阅 0/1/2 | `tools/examples/69.0-mqtt-basics/principle/main.go`、`tools/examples/69.1-access/principle/main.go` |
| `[2]` | [69.2 设备影子与物模型](../../../v2/L4-组件与技术/69-物联网/69.2-设备影子与物模型.md) | desired `power=true,target_temp=26`、上报 `power=true,current_temp=23.5`、旧 `version=1` 再写 | `tools/examples/69.2-shadow/demo/main.go` |
| `[3]` | [69.3 海量连接与消息](../../../v2/L4-组件与技术/69-物联网/69.3-海量连接与消息.md) | 100 万设备、30s 上报周期、裸连接 886 B、20 万条/s 投递预算；fan-out 50；1000 条 JSON 54000 B → 合并 18464 B；共享订阅 8 条 | `tools/examples/69.3-batch/`、`tools/examples/69.3-amplify/principle/main.go` |
| `[4]` | [69.4 边缘计算与断网续传](../../../v2/L4-组件与技术/69-物联网/69.4-边缘计算与断网续传.md) | 21.2 ms/条 vs 26.0 µs/条；1000 条组提交；5000 台 ÷ 10s = 500 条/s；WAL 318,893 B/1000 条、SQLite 274,432 B/1000 条；3 天 | `tools/examples/69.4-edgequeue/` |
| `[5]` | [69.5 固件升级 OTA](../../../v2/L4-组件与技术/69-物联网/69.5-固件升级-OTA.md) | 30MB 固件、100/10 kbps 吞吐；首批 1 万×1%、100 万×0.1%；A/B 两次启动失败；4096 B 确定性固件改第 100 字节 | `tools/examples/69.5-ota/principle/main.go` |

改任一节的输入或公式，这里就应当对不上；对不上以该节原理版的原始回显为准，并回头改概论。
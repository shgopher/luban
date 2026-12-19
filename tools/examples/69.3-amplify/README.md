# 69.3-amplify：消息放大账本与 Mosquitto 2.0.18 实跑

[69.3 海量连接与消息](../../../v2/L4-组件与技术/69-物联网/69.3-海量连接与消息.md) 的配套代码：原理版用 48 行 Go 把「普通订阅复制、共享订阅分摊、群控按每拍预算」算成可对账的数字；生产版在真实 Mosquitto 2.0.18（Docker，alpine:3.20）上验共享订阅、broker 指标、三条失败路径与配置回滚。上行合并省字节的代码在相邻目录 [69.3-batch](../69.3-batch/README.md)。

## 目录

| 路径 | 是什么 |
|---|---|
| `principle/main.go` | 原理版：订阅表 + 共享组轮转 + 每拍预算，无外部依赖 |
| `production/start.sh` | 在宿主机用 `alpine:3.20` 起 `luban693` 容器（装 mosquitto 2.0.18，1883，允许匿名——仅验证用） |
| `production/run_demo.sh` | 容器内脚本：共享订阅 4/4、`$SYS` 指标、三条失败路径、配置回滚 |
| `production/mosquitto.conf` | 正常配置：`sys_interval 10` |
| `production/mosquitto.conf.nosys` | 坏配置：1884 端口 + `sys_interval 0`（$SYS 静默） |
| `production/mosquitto.conf.recover` | 回滚后的上一版配置：1884 端口 + `sys_interval 10` |
| `production/bench/` | 消息侧压测客户端（Go，`github.com/eclipse/paho.mqtt.golang v1.5.1`）：QoS 0/1 发布与 fan-out |
| `raw/` | 本轮实跑的原始输出：`env.txt`、`principle.txt`、`prod-demo.txt`、`bench.txt`、`batch.txt` |

## 跑法

原理版（任意装了 Go 1.21+ 的机器；本轮是在 `golang:1.27.1-bookworm` 容器里跑的）：

```bash
cd principle
gofmt -l . && go vet ./... && go run .
```

生产版（在远程 Ubuntu 24.04.1 宿主机的 Docker 29.10.2 上执行）：

```bash
sh production/start.sh                       # 起 luban693，打印 mosquitto version 2.0.18
docker cp production luban693:/work
docker exec luban693 sh /work/run_demo.sh    # 6 步，约 40 秒（等两次 sys_interval）
```

压测（可选，结果受宿主负载影响）：

```bash
cd production/bench
docker run --rm -v "$PWD":/app -w /app golang:1.27.1-bookworm \
  sh -c 'CGO_ENABLED=0 go build -o mqbench .'
docker cp mqbench luban693:/work/mqbench
docker exec luban693 sh -c '/work/mqbench -mode q0pub -n 200000 -size 100'
docker exec luban693 sh -c '/work/mqbench -mode q1pub -n 20000 -size 100'
docker exec luban693 sh -c '/work/mqbench -mode fanout -subs 50 -n 2000 -size 100'
```

跑完清理：`docker rm -f luban693`。

## 真实输出（本轮，2026-12-18 UTC）

环境（`raw/env.txt`）：Ubuntu 24.04.1 LTS，Linux 6.8.0-48-generic x86_64，Docker 29.10.2，宿主机 1 vCPU（`nproc=1`）、内存 1968 MB，压测开始时 load average 8.90；容器 `alpine:3.20`（id `d9e853e8…`），mosquitto 2.0.18；Go 容器 `golang:1.27.1-bookworm`（id `8d48e12e…`），go1.27.1 linux/amd64。

原理版（`raw/principle.txt`，`gofmt -l .` 无输出、`go vet` 通过）：

```text
① 1 条遥测 × 3 个消费者 = 3 条投递
② 8 条命令 × 共享组 gw = 8 条投递（网关-1 4 条，网关-2 4 条）
③ 群控第 1 拍：40 条（累计 40/100）
③ 群控第 2 拍：40 条（累计 80/100）
③ 群控第 3 拍：20 条（累计 100/100）
```

生产版（`raw/prod-demo.txt`）：

```text
== 1. 可验：共享订阅 2 个实例，8 条命令 4/4 分掉 ==
网关-1：4 条（m2 m4 m6 m8）
网关-2：4 条（m1 m3 m5 m7）
== 2. 可验：broker 级指标 ==
publish/messages/received = 8
publish/messages/sent = 8
load/messages/received/1min = 27.41
== 3. 失败路径 A：漏写 $share/ ==
网关-1：8 条，网关-2：8 条，合计 16 次投递（应为 8）
== 4. 失败路径 B：主题多一层 ==
网关收到：0 条（发布到了 dev/1001/cmd/ack，订阅的是 dev/+/cmd）
== 5. 失败路径 C：sys_interval 0 ==
Timed out
退出码=27
== 6. 可退：切回上一版配置重启 ==
mosquitto version 2.0.18
退出码=0
```

压测（`raw/bench.txt`，每项 3 次，100B 载荷、回环、无 TLS；宿主 load 8.9，另一时段波动见正文）：

```text
q0pub       200000 条：8.923s / 9.199s / 12.695s → 22,413 / 21,743 / 15,754 条/秒
q1pub        20000 条：5.756s / 5.968s / 3.462s  →  3,475 /  3,351 /  5,777 条/秒
fanout subs=1  50000 条：2.634s / 4.3s / 3.545s   → 18,982 / 11,627 / 14,104 条/秒
fanout subs=50 2000 条×50：3.412s / 10.505s / 11.364s → 29,305 / 9,519 / 8,800 条/秒（投递 100000/100000）
```

## 读这些输出时要记住的三件事

1. **共享订阅只保证「每条只给组内一个成员」，不是严格轮流。** 实测里网关-1 拿到的是 m2/m4/m6/m8，另一次跑又反过来——首条落到谁手里不固定。原理版用轮转只是为了把「总量 8、每家 4」算清楚。
2. **`$SYS` 是周期发布的**（`sys_interval 10` 秒一次），发完马上读会拿到上一轮的旧值；脚本里 `sleep 11` 是等一个刷新周期。`publish/messages/received` 只数 PUBLISH，适合对账；`load/messages/received/1min` 含控制包和 `$SYS` 自身，只看趋势。
3. **压测数字受共享宿主负载影响大。** 宿主机只有 1 个 vCPU 且与其他容器共享，load average 在 3–27 之间波动；同一项 3 次能差 2–3 倍，所以正文只给区间与量级结论，不把某个绝对值当容量承诺。
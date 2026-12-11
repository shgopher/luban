# 47.8 网关容量与控制面：示例区

对应节：[47.8 网关容量与控制面](../../v2/L4-组件与技术/47-网关与入口/47.8-网关容量与控制面.md)

这里有三件东西：两个不依赖任何组件的 Go 程序（把「坏配置扩散」和「两段式容量」算出来），一套能真跑的 Envoy 1.31 + 自写 ADS 控制面（八幕，含三类坏配置、控制面宕机、单核 QPS、连接上限、插件衰减、回滚），以及压测器。

## 一、原理版

```
cd principle
go run ./xdsnack    # 轮询 vs SotW+NACK：坏配置会扩散到几个实例
go run ./capacity   # 两段式容量：10 核为什么不够
```

本机输出（Go 1.27.1，macOS，2026-12-11）：

```
控制面要推 3 版：v1、v2、v3（v3 里 /api 出现两次）
轮询：3/3 个实例把 v3 装进了内存——坏配置在 5 秒内扩散到全部实例
SotW：0/3 个实例接受了 v3；控制面停在 v2，收到 3 个 NACK（最后一个 nonce=3）
数据面当前版本：gw-1=v2 gw-2=v2 gw-3=v2
NACK 内容：v3(nonce=3): 路由 "/api" 重复
```

```
实测系数：1 vCPU / 43% 水位 / 4300 QPS；打满 11000 QPS；fd 65536，自身占用 70
目标：50000 QPS

第一段 算核数：
  按 40% 水位：50000 / 4300 = 11.6 核
  按打满：      50000 / 11000 = 4.5 核
  → 取 12 核：这是「算力够」的答案，和「能上线」不是一回事

第二段 用连接数与单机上限否决：
  常驻并发连接 = 50000 QPS × 300ms = 15000 条
  单实例按 fd 算的连接上限 = 65536 - 70 = 65466 条
  按每台 4 核（17200 QPS）算，至少 3 台
  N+1：挂 1 台后剩 3 台 × 17200 = 51600 QPS，仍 ≥ 50000 → 需要 4 台 × 4 核 = 16 核
  每台连接数 = 15000 / 4 ≈ 3750 条，远低于 65466 的单机上限

换个场景：100000 条 WebSocket 长连接（QPS 很低）
  按连接数算：至少 2 台；N+1 后 3 台
  这时「每核 QPS」算得再准也没用：内存与 fd 先到顶
```

说明：

- `xdsnack` 没有随机数，每次输出一样。它只模拟一件事：数据面拿到一版配置会不会先校验、控制面收到 NACK 会不会停。
- `capacity` 的三个系数来自 `prod/REPORT-prod.txt` 的实测（1 vCPU / 43% 水位 4300 QPS / fd 1024 时 952 条）。换机器要改常量，方法不变。
- 第二段的「N+1 后 4 台」不是拍脑袋：程序里就是个循环，挂一台剩下的扛不住目标就再加一台。

## 二、生产版

前置：Docker 可用；镜像 `envoyproxy/envoy:v1.31-latest`（容器内 Envoy 1.31.10）、`alpine:3.20`；Go 1.24+；python3。

```
bash run.sh                 # 跑完自动清容器
```

脚本顺序：编译三个 Go 程序 → 起后端与控制面 → A 首版生效 → B 传播延迟（5 次）→ C proto 坏配置（CDS NACK）→ C2 引用坏配置（LDS NACK）→ C3 业务错配置（全部通过、请求 404）→ D 停控制面 → E 单核 QPS → F fd 1024 下的连接上限 → G ext_authz 衰减 → H 回滚。

真实输出见 `REPORT-prod.txt`（2026-12-11 一次完整运行）。几个关键数：

| 幕 | 结论 |
|---|---|
| A | bootstrap 里一条路由都没有，全部从 ADS 拿；`/api/ok` 200、`/api/v2` 404 |
| B | 推一版到流量变过来：56–59ms（本机 loopback，单实例；多次运行 52–62ms） |
| C | cluster 名空 → `Proto constraint validation failed`，CDS NACK；`/api/ok` 仍 200 |
| C2 | route 指向未知 cluster → `route: unknown cluster 'ghost'`，LDS NACK；`/api/ok` 仍 200 |
| C3 | 把路径改写到不存在的地址 → 三处校验全过、`nacks:0`，但 `/api/ok` 变 404 |
| D | 停掉控制面，`/api/v4` 连续 5 次 200；重启后控制面是空的，要重新推 |
| E | 1 vCPU / 43% 水位 ≈ 4300 QPS；打满（106%）≈ 0.9–1.2 万 QPS，P50 0.2ms |
| F | fd 限 1024 → 成功 952 条，第 953 条开始握手超时（不是 503） |
| G | 同并发下无插件 11143 QPS，挂 ext_authz 后 4277 QPS（-62%） |
| H | 推回 v1，插件消失，QPS 回到 9543 |

## 三、目录

```
principle/xdsnack/      控制面传播的两种模式（无依赖）
principle/capacity/     两段式容量计算器
prod/backend/           后端（/api/ok、/api/v2、/api/v4、/api/slow）
prod/controlplane/      ADS 控制面（go-control-plane v0.14.0）+ ext_authz 服务
prod/bench/            压测器（QPS 模式 / 建连接模式）
prod/conf/bootstrap.yaml  Envoy 启动配置：只有 xds 集群与 admin
prod/run.sh             八幕实测脚本
prod/REPORT-prod.txt    一次完整运行的真实回显
```

## 四、复跑会漂的数

- QPS / P99：Docker Desktop 共享虚拟机，随宿主负载浮动。同一台机器多次跑，43% 水位在 4200–5100 QPS、打满在 0.9–1.3 万 QPS 之间。倍数关系（挂插件掉 40%–60%）比绝对值稳。
- 传播延迟：52–62ms 是 loopback 单实例，跨机房要加 RTT 与实例数。
- 连接上限：952 = 1024 - Envoy 自身约 70 个 fd。改 `--ulimit` 会线性变化。

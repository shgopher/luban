# 59.2 交付周期与吞吐 · 示例区

对应正文：[59.2 交付周期与吞吐](../../../v2/L5-工程效能/59-研发效能度量/59.2-交付周期与吞吐.md)

两层演示共用同一组输入：12 周（84 天）的 176 条工单事件（`production/events.csv`）。

- **原理版** `principle/main.go`：Go 事件仿真，生成工单流并算出吞吐 λ、时间加权 WIP L、周期分布（P50 / P85 / P95 / 均值 / 最长）、等待占比，并当场核对利特尔法则。
- **生产版** `production/`：把这 176 条事件回填进 Prometheus 2.55.1 的 TSDB，用 PromQL 算同样的数，再落成记录规则与告警规则；含 4 条失败路径与可退脚本。

## 目录

```text
59.2-cycle-throughput/
├── README.md
├── principle/
│   └── main.go                 # 原理版：约 176 行，只用 Go 标准库
├── production/
│   ├── backfill/main.go        # 读 events.csv，输出 OpenMetrics 文本
│   ├── events.csv              # 176 条工单：arrive_days,start_days,done_days
│   ├── prometheus.yml          # Prometheus 配置（不抓取外部目标，只读回填数据）
│   ├── rules.yml               # 4 条记录规则 + 1 条告警规则
│   ├── rules_test.yml          # promtool test rules 的告警单测
│   ├── run.sh                  # 原理版 + 回填 + 建块 + 起 Prometheus + 查询
│   ├── failures.sh             # 4 条失败路径：粗桶 / 只统计 84 天内关闭 / 窗口错配 / 保留期太短
│   └── rollback.sh             # 改坏规则 → 单测 FAIL → 恢复 .bak → PASS
└── raw/                        # 2026-12-17 远程 Ubuntu Docker 实跑回显
```

## 前置条件

- Docker（实测 29.10.2）、curl、python3（仅用于解析 JSON 回显）。
- 镜像：`prom/prometheus:v2.55.1`（digest `sha256:2659f4c2ebb718e7695cb9b25ffa7d6be64db013daba13e05c875451cf51b0d3`）、`golang:1.27.1-bookworm`（digest `sha256:8d48e12ec56735e9358640898b9d9b9fcca110612ed8a5567438c0a1baa24e66`）。
- 测试环境：远程 Ubuntu 24.04.1 LTS（内核 6.8.0-48-generic x86_64，1 核 1968MB），Docker 29.10.2，Go 1.27.1（`raw/env.txt`）。

## 跑法

### 原理版

```bash
cd principle
GO111MODULE=off go run main.go          # 想看事件明细可加 -csv out.csv
```

或直接用 Docker（不依赖本机 Go）：

```bash
docker run --rm -v "$PWD/principle":/src -w /src -e GO111MODULE=off \
  golang:1.27.1-bookworm sh -c 'go vet main.go && go run main.go'
```

### 生产版

```bash
cd production
bash run.sh          # 约 20–30 秒（首次需拉镜像；等 15 秒让规则评估一次）
bash failures.sh     # 4 条失败路径
bash rollback.sh     # 可退闭环
```

三个脚本都会自己起容器、结束前删掉自己的容器与临时目录（`mktemp -d`），端口默认 19092 / 19093 / 19094，可用 `PORT=...`、`PORT2=...` 改。

脚本内部做的事：生成 OpenMetrics（样本时间为 `now - 60s`，回填 95 天，每天 1 个样本）→ `promtool tsdb create-blocks-from openmetrics` 建块 → 启动 Prometheus（`--storage.tsdb.retention.time=120d --web.enable-lifecycle`）→ 用 HTTP API 查询。

## 真实输出（2026-12-17，远程 Ubuntu Docker）

完整回显见 `raw/`：`principle-go.txt`、`run.txt`、`failures.txt`、`rollback.txt`、`env.txt`、`cleanup.txt`。

### 原理版

```text
12 周完成 176 件；吞吐 λ = 14.67 件/周
时间加权平均在制品 L = 7.68 件
交付周期（小时）：
  P50    83.0   约  3.5 天
  P85   173.4   约  7.2 天
  P95   213.8   约  8.9 天
  均值   99.6   约  4.1 天；最长 266.2 小时
  超过均值的工单 42%
  排队等待占周期 41%；中位等待 4.0 小时
窗口：首件到达到最后一件完成 = 93.8 天；按整 95 天同窗口统计
利特尔法则（同窗口）：L/λ_T = 7.68/12.97 = 99.6 小时，实测均值 99.6 小时
若错用 84 天窗口：88.0 小时 —— 与实测差 -12%，是窗口不一致，不是法则失效
若吞吐不变、在制品减半：W ≈ 49.8 小时（2.1 天）
```

### 生产版（Prometheus 2.55.1）

```text
P50(小时) = 83.33
P85(小时) = 173.78
P95(小时) = 214.40
95 天内关闭件数 = 176.00457726556343
吞吐(件/周) = 12.968759135996018
时间加权 WIP L(件) = 7.6850240596750705
预测周期 W=L/λ(小时) = 99.55339565243415
effort:delivery_cycle_p85_seconds = 625614.5454545454
effort:delivery_throughput_per_week = 12.968756965969888
effort:delivery_wip_avg = 7.685022581043788
effort:delivery_cycle_predicted_hours = 99.55339567262843
DeliveryCycleSloBreach firing P85 交付周期超过 6 天 value= 6.256145454545454e+05
```

P85 原理版 173.4 小时 vs 生产版 173.78 小时（直方图桶宽 6 小时的插值误差）；预测周期 99.6 vs 99.55 小时，对得上。

### 失败路径

```text
正确口径 P85                = 173.78 小时
失败 1 粗桶 P85             = 216.13 小时（+42.35 小时，+24.4%）
失败 2 只统计 84 天内关闭   = 143.70 小时（-30.08 小时，-17.3%）
正确口径预测周期            = 99.55 小时
失败 3 窗口错配预测周期     = 88.03 小时（-11.53 小时，-11.6%）；错用 84 天吞吐 = 14.67 件/周
== 失败 4：保留期 15 天（默认值）会删掉 95 天历史块 ==
启动日志里 'Deleting obsolete block' 行数 = 81
保留 15 天后 95 天内关闭件数 = 31.0746
保留 15 天后 P85(小时) = 223.50
```

### 可退

```text
改坏：expr: effort:delivery_cycle_p85_seconds > 10 * 86400
FAILED: alertname: DeliveryCycleSloBreach, time: 2m ... got:[]
promtool test rules 退出码 = 1
恢复：expr: effort:delivery_cycle_p85_seconds > 6 * 86400
SUCCESS
promtool test rules 退出码 = 0
== 可退闭环：FAIL(1) -> 恢复 -> PASS(0) ==
```

## 哪些数会漂

- `increase(...[95d])` 会按窗口边界外推，176 条常显示成 `176.0023`–`176.0046`；P85 在 173.7–173.8 小时之间摆动，属正常。
- 回填的样本时间锚在脚本启动时的 `now - 60s`；Prometheus 默认 5 分钟 lookback，所以脚本要在 5 分钟内启动并查询，否则会查不到（重跑脚本即可）。
- 记录规则每 15 秒评估一次，`run.sh` 在 `/ready` 后固定等 16 秒；机器慢时可加长等待。
- 原理版和服务时间、到达率都写死种子 17；换 Go 版本不影响结果（只用标准库），但改种子会换一组数。
- 端口 19092 / 19093 / 19094 是本地测试值，远程若被占用，用 `PORT` / `PORT2` 覆盖。

## 已知坑（都踩过并已修）

1. **OpenMetrics 样本时间戳单位是秒**，不是毫秒；写毫秒会被当成秒再乘 1000，Prometheus 启动时以 `Deleting obsolete block` 清掉，只剩最后 1 块。
2. **周期秒数要 `(done-arrive)*86400`**，写成 `*3600` 会让所有工单落进最小桶。
3. **保留期必须 ≥ 95 天**；Prometheus 默认 15 天会删掉历史块（失败路径 4 实测删了 81 块）。
4. **容器写 TSDB 目录的权限**：容器内 Prometheus/promtool 不是 root，挂载目录要可写；脚本用 `chmod 777` / `chmod -R a+rwX` 处理。
5. **`rules_test.yml` 的阈值**：6 天 = `6 * 86400 = 518400` 秒，测试样本要大于它（脚本用 600000/625600/650000），否则告警不会触发。
6. **`promtool test rules` 不会帮你查 PromQL 在真实数据上的值**：记录规则的值靠 `run.sh` 起服务后查 `/api/v1/query` 验证；单测覆盖的是告警阈值逻辑。

## 清理

远程验证只建 `/root/luban592-20261217/` 与 `luban592-*` 前缀容器（均为 `--rm` 或脚本 trap 删除），跑完已 `rm -rf /root/luban592-20261217`，`raw/cleanup.txt` 记录确认结果；未触碰服务器上既有容器、镜像与数据。

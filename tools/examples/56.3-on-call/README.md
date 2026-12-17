# 56.3 on-call · 可运行示例

对应节：[56.3 on-call：值班、升级路径、runbook](../../v2/L5-工程效能/56-稳定性工程/56.3-on-call.md)

正文里的 Go 片段、YAML 与输出都是摘录；这里放完整源码、配置、远程验证脚本与原始回显。远程验证在 2026-12-17 完成，环境为 Ubuntu 24.04.1 LTS（1 核 2G，内核 6.8.0-48-generic）+ Docker 29.10.2 + `prom/prometheus:v2.54.1` + `prom/alertmanager:v0.27.0` + `alpine:3.20` + `golang:1.24-alpine`（Go 1.24.13）。

## 目录

- `principle/main.go`：原理版升级时间盒模拟器（只依赖标准库），固定三起事故 INC-1/2/3
- `production/order/main.go`：订单指标替身，`:9101` 暴露 `order_error_ratio 0.12` 与 `/healthz`
- `production/pager/main.go`：最小值班网关，`:9102` 接 Alertmanager webhook，负责 page、ack、升级时间盒、手动升级、演练重置
- `production/prometheus/prometheus.yml`、`rules.yml`：生产配置（不带 `drill` 标签）
- `production/prometheus/rules-drill.yml`、`rules-misroute.yml`：演练场景用（多一个 `drill` 标签；misroute 把 `service` 改成 `payment`）
- `production/alertmanager/alertmanager.yml`：生产路由（`service="order"` → 值班网关，其余落 `blackhole`）
- `production/alertmanager/alertmanager-drill.yml`、`alertmanager-bad.yml`：演练分组版与坏配置（route 指向不存在的 receiver）
- `production/run-remote.sh`：一键远程验证脚本（只创建/删除 `luban563-*` 容器、`luban563-net` 网络与 `/root/luban563-20261217/`）
- `raw/`：原始回显（原理版 `00-principle-local-go.txt`、`01-principle-remote-docker.txt`；生产版 `00-env.txt`、`01-prod-ready.txt`、`02`–`05`、`06a`–`06c`、`07-pager-full.log`、`08-prom-buildinfo.json`、`09-am-status.json`）

## 原理版跑法

```bash
# 本机 Go 1.24+
cd principle && go vet main.go && go run main.go

# 远程 Ubuntu + Docker（1 秒代表 1 分钟不涉及，纯逻辑模拟）
docker run --rm -v "$PWD/principle:/w" -w /w golang:1.24-alpine \
  sh -c 'go version && go vet main.go && go run main.go'
```

输入固定：`ackTimeout=5` 分钟，四层 `primary(order)` → `secondary(platform)` → `manager` → `director`；INC-1（P1，3 分钟 ack）、INC-2（P0，12 分钟 ack）、INC-3（P0，无人 ack）。本机 Go 1.27.1（darwin/arm64）与远程 Docker Go 1.24.13（linux/amd64）输出逐字一致：

```text
原理版：升级路径是时间盒（每层 5 分钟，超时无人 ack 就叫下一层）
输入：4 层 primary → secondary → manager → director；ackTimeout=5 分钟

== INC-1 P1 开始（02:00）==
  + 0min  page primary(order)         首轮
  + 3min  primary(order) ack，停止升级

== INC-2 P0 开始（02:00）==
  + 0min  page primary(order)         首轮
  + 5min  page secondary(platform)    上一位未 ack，升级
  +10min  page manager                上一位未 ack，升级
  +12min  secondary(platform) ack，停止升级

== INC-3 P0 开始（03:20）==
  + 0min  page primary(order)         首轮
  + 5min  page secondary(platform)    上一位未 ack，升级
  +10min  page manager                上一位未 ack，升级
  +15min  page director               上一位未 ack，升级
  无人 ack：四层都叫过，仍未接 → 触发备用流程（二线负责人/事故响应）

== 值班负荷 ==
  primary(order)         3 次
  secondary(platform)    2 次
  manager                2 次
  director               1 次
  本班次共 8 次呼叫（3 起事故，5 次升级）
  判据：夜班 >1 次/班、或 >20% 的呼叫无人立即接，就要改路由/阈值/排班
```

## 生产版跑法

远程 Ubuntu 上自建目录执行（只建 `/root/luban563-20261217/`，脚本 trap 清理 `luban563-*` 容器与 `luban563-net` 网络）：

```bash
# 上传 tools/examples/56.3-on-call/{principle,production} 到远程 /root/luban563-20261217/ 后：
cd /root/luban563-20261217 && sh production/run-remote.sh
```

拓扑：`prom/prometheus:v2.54.1`（`:35632`）抓 `luban563-order:9101` 的 `order_error_ratio`，规则 `OrderErrorRateHigh`（`> 0.05`）发 `prom/alertmanager:v0.27.0`（`:35631`）；Alertmanager 按 `service="order"` 把 firing POST 给值班网关（`:35630`）；网关 `-step 5s` 把时间压缩成 1 秒 = 1 分钟（5s 代表 5 分钟时间盒）。

关键结果（原始回显在 `raw/`）：

| 场景 | 操作 | 真实结果 |
|---|---|---|
| 启动 | 起四个容器 | `order_error_ratio 0.12`；`alertmanager_ready_http=200`；启动瞬间规则 `inactive`（尚未到下一轮评估） |
| A 正常路径 | drill=A firing，立即 ack | `+0s page primary(order)` → `+0s primary(order) ack，停止升级` |
| B 升级路径 | primary 不接，脚本在 +12s 让 secondary ack | `+5s secondary`、`+10s manager`、`+12s secondary(platform) ack，停止升级` |
| C 失败路径 1 路由写错 | 规则标签改成 `service=payment` | Alertmanager 里 `active`（等 46 秒查到），`gateway_firing_count=0` |
| D 失败路径 2 四层失联 | 不 ack | `+0/+5/+10/+15s` 叫满四层，`+20s 无人 ack → 触发备用流程` |
| E 可退 | 手动升级 / 静默 / 坏配置回滚 | `escalated: secondary(platform)`；静默期间 `gateway_firing_count_while_silenced=0`；坏配置 `check_bad_rc=1`、恢复后 `check_good_rc=0`、`alertmanager_ready_http=200` |

版本证据：`raw/08-prom-buildinfo.json` 显示 Prometheus `2.54.1`（revision `e6cfa720…`）；`raw/09-am-status.json` 显示 Alertmanager `0.27.0`（revision `0aa3c2aa…`）；`raw/00-env.txt` 记录 OS、Docker、镜像 sha256。

## 浮动与边界说明

- 时间戳（如 `08:34:26 UTC`、`08:36:48 UTC`）、静默 ID 每次运行都会变；`wait_alert_in_alertmanager_seconds=46` 是远程机器当时并发负载高（同机还有别的实验在跑）测到的，不是机制固有延迟。
- 场景 C 的 `gateway_firing_count=0` 是结论，等待秒数只代表轮询耗时；按 `service=payment` 路由不到 `service=order`，所以永远到不了网关。
- 演示用 `alertmanager-drill.yml` 多了 `drill` 标签和分组，保证每个场景是新的告警组、立即收到一次 firing 通知；`alertmanager.yml` 是不带 `drill` 的生产配置。
- 值班网关把 page 打印到日志，没有接入真实电话/短信；PagerDuty 升级策略（Terraform `pagerduty_escalation_policy`）与 Grafana OnCall 未实跑，正文已标「未验证 + 缺账号」。
- 远程临时目录 `/root/luban563-20261217` 在 raw 下载到本地后已删除；脚本只清理自建资源，不碰同机其它容器。
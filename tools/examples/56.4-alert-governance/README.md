# 56.4 告警治理 · 可运行示例

对应节：[56.4 告警治理](../../../v2/L5-工程效能/56-稳定性工程/56.4-告警治理.md)

正文里的 Go 片段、规则文件、命令和输出都是摘录；这里放完整源码、Prometheus 规则与单测、Alertmanager 配置、远程验证脚本与原始回显。远程验证在 2026-12-17 完成，环境为 Ubuntu 24.04.1 LTS（内核 6.8.0-48-generic，1 核 2G）+ Docker 29.10.2 + `golang:1.24-alpine`（Go 1.24.13）+ `prom/prometheus:v2.55.1` + `prom/alertmanager:v0.27.0`。

## 目录

- `principle/main.go`：原理版「告警存量审计器」，输入 8 条告警，按每周噪声排序并输出 4 条记分卡规则，任一不达标退出码 1
- `production/rules.yml`：4 条 Prometheus 告警规则（症状 `CheckoutHighErrorRate` / 原因 `NodeCPUHigh` / 容量 `OrderMQConsumerLagHigh` / 证书 `CertExpirySoon`），每条带 `severity`、`team`、`runbook` 标签
- `production/rules_test.yml`：`promtool test rules` 单测（10% 5xx 该响、1% 5xx 不该响）
- `production/rules-regressed.yml` + `rules_test_regressed.yml`：失败路径 B，阈值被改坏（0.05 → 0.50）的回归样本
- `production/rules-bad.yml`：失败路径 A，缺 `runbook` / `team` 标签的规则样本
- `production/alertmanager.yml`：路由（P1→oncall / P2→ticket / P3→default）+ 抑制（P1 抑制 P3）
- `production/alertmanager-noinhibit.yml`：失败路径对照，不带抑制规则
- `production/alertmanager-bad.yml`：失败路径 C，路由引用不存在的 receiver
- `production/prometheus.yml`：抓取 `luban564-backend:9100`，1s 评估，告警发往 `luban564-am:9093`
- `production/backend/main.go`：模拟订单服务指标端点（默认 1% 5xx、CPU 15%；`/break` 切到 10% 5xx、CPU 92%；`/fix` 恢复）
- `production/webhook/main.go`：最小 webhook 接收器，按行打印 `RECV receiver=… status=… alert=… severity=… team=…`
- `production/labelcheck/main.go`：CI 元数据门禁，检查每条 alert 是否带 `severity` / `team` / `runbook`
- `production/run-remote.sh`：一键复现静态检查、三条失败路径、带/不带抑制的实时链路、静默与规则回滚
- `raw/`：原始输出（`00` 环境、`01` 静态检查、`02` 无抑制、`03` 带抑制、`04` 静默与回滚、`05` 三条 CI 失败路径、`06` 原理版）
- 二进制不入库：`backend` / `webhook` / `labelcheck` / `principle` 由下面命令在远程用 `golang:1.24-alpine` 临时构建到 `/tmp/luban564/bin/`

## 原理版跑法

```bash
# 本机 Go 1.24+（只依赖标准库）
go run principle/main.go

# 远程 Docker（Go 1.24.13，或直接 go run main.go）
docker run --rm -v "$PWD/principle:/w" -w /w golang:1.24-alpine sh -c 'go vet main.go && go run main.go'
```

输入固定为 8 条告警。手算核对：`node-cpu-high` 每周噪声 = 200 × (100−5)/100 = 190.0；`mq-lag` = 50 × 70/100 = 35.0；`checkout-error-budget` = 12 × 10/100 = 1.2；合计 `fires=348`、`noise=279.4`、噪声比 `279.4/348=80.3%`；缺 owner 2 条（`node-cpu-high`、`old-service-restart`）、缺 runbook 1 条（`cert-expiry`，P2，所以 `critical_missing_runbook=0`）、超过 180 天未评审 2/8=25%。真实输出（`raw/06-principle.txt`，退出码 1）：

```text
== 告警存量审计：按每周噪声从大到小 ==
node-cpu-high            P2 fires=200 actionable=5  % noise= 190.0 stale=200天 owner=<空>   runbook=true  <- 过期未评审
old-service-restart      P3 fires=40  actionable=10 % noise=  36.0 stale=400天 owner=<空>   runbook=true  <- 过期未评审
mq-lag                   P2 fires=50  actionable=30 % noise=  35.0 stale=60 天 owner=order runbook=true
cart-5xx                 P1 fires=30  actionable=60 % noise=  12.0 stale=45 天 owner=cart  runbook=true
disk-90                  P3 fires=8   actionable=50 % noise=   4.0 stale=30 天 owner=infra runbook=true
checkout-error-budget    P1 fires=12  actionable=90 % noise=   1.2 stale=10 天 owner=order runbook=true
login-fail-rate          P1 fires=6   actionable=80 % noise=   1.2 stale=5  天 owner=auth  runbook=true
cert-expiry              P2 fires=2   actionable=100% noise=   0.0 stale=120天 owner=infra runbook=false
== 记分卡 ==
fires=348 noise=279.4 noise_ratio=80.3% missing_owner=2 missing_runbook=1 critical_missing_runbook=0 stale=2(25%)
FAIL 噪声比 <= 30%
PASS P0/P1 无缺 runbook
FAIL 无 owner 的告警 = 0
FAIL 过期未评审 <= 20%
EXIT=1
```

## 生产版跑法

先把源码上传到远程自建目录 `/tmp/luban564/`，在远程用 `golang:1.24-alpine` 编译三个小二进制（构建缓存放 `/tmp/luban564/.gocache`，避免每次重编标准库）：

```bash
cd /tmp/luban564
for p in production/labelcheck production/backend production/webhook principle; do
  docker run --rm -v /tmp/luban564:/work -v /tmp/luban564/.gocache:/cache \
    -e GOCACHE=/cache -w /work/$p golang:1.24-alpine \
    go build -o /work/bin/$(basename $p) main.go
done
chmod -R a+rX /tmp/luban564        # prom/alertmanager 镜像以 nobody 运行，挂载文件需可读
bash production/run-remote.sh /tmp/luban564
```

脚本只创建/清理 `luban564-*` 容器和 `luban564-net` 网络，宿主端口用 `127.0.0.1:28640/28641/28643`（避开同机其他验证任务）。

### 静态检查（`raw/01-static-checks.txt`）

| 命令 | 真实结果 |
|---|---|
| `promtool check rules rules.yml` | `SUCCESS: 4 rules found`，RC=0 |
| `promtool test rules rules_test.yml` | `SUCCESS`，RC=0 |
| `amtool check-config alertmanager.yml` | `SUCCESS`；`1 inhibit rules`、`3 receivers`，RC=0 |

### 实时链路：不带抑制 vs 带抑制

`raw/02-live-noinhibit.txt`（`alertmanager-noinhibit.yml`，缺抑制）：健康态无活跃告警；调 `/break` 后 Prometheus 两条都 firing，webhook 收到 2 条通知：

```text
RECV receiver=default-webhook status=firing alert=NodeCPUHigh severity=P3 team=infra
RECV receiver=oncall-webhook status=firing alert=CheckoutHighErrorRate severity=P1 team=checkout
-- 通知条数（缺抑制）：2 --
```

`raw/03-live-inhibit.txt`（`alertmanager.yml`，带抑制）：Prometheus 仍是两条 firing，`amtool alert query` 只看到 `CheckoutHighErrorRate` active；加 `--inhibited` 看到 `NodeCPUHigh` suppressed；webhook 只收到 1 条：

```text
-- Alertmanager 看到的告警（含抑制状态）--
Alertname              Starts At                Summary           State
CheckoutHighErrorRate  2026-12-17 08:39:54 UTC  结算接口 5xx 比例超过 5%  active
-- 包含被抑制的告警（--inhibited）--
Alertname    Starts At                Summary        State
NodeCPUHigh  2026-12-17 08:40:00 UTC  节点 CPU 使用率超过 80%  suppressed
-- webhook 收到（带抑制）--
RECV receiver=oncall-webhook status=firing alert=CheckoutHighErrorRate severity=P1 team=checkout
-- 通知条数（带抑制）：1 --
```

注意时序：`NodeCPUHigh`（原因类）的 `for: 15s` 故意比 `CheckoutHighErrorRate`（症状类，约 10s 内 firing）长，保证 P1 先进入 firing，P3 才被抑制。如果原因告警比症状告警先通知，抑制规则来不及拦截——这是实战里很常见的坑，抑制的 `source` 必须是更早 firing 的症状告警。

### 可退（`raw/04-silence-and-reload.txt`）

| 手段 | 命令 | 真实回显 |
|---|---|---|
| 临时静默误报 | `amtool silence add --duration=2m --author=luban564 --comment="owner=checkout: 演练临时静默误报" alertname=CheckoutHighErrorRate` | 返回 ID `b191e1a5-73f0-416f-99e9-f58e7cdf9966`；`silence query` 显示 Ends At `2026-12-17 08:42:15 UTC` 与 comment |
| 调参导致漏报 → 回滚 | 把 `rules.yml` 换成阈值 0.50 的版本 → `POST /-/reload` 200 → 告警消失（只剩 `NodeCPUHigh`）→ 恢复 `rules.yml` → reload 200 → `CheckoutHighErrorRate` 回到 firing | `reload_http=200` / `PROM_ALERT … CheckoutHighErrorRate state=firing` |
| 坏配置 reload 兜底 | 写入语法错误的 `rules.yml` → `POST /-/reload` | `reload_http=500`，body：`failed to reload config: one or more errors occurred while applying the new configuration`；旧规则仍生效，P1 仍在 firing；修回后 `reload_http=200` |

### 三条失败路径（`raw/05-failure-paths.txt`）

- **A 元数据门禁**：`./bin/labelcheck production/rules-bad.yml` → `FAIL alert=CheckoutHighErrorRate missing=runbook`、`FAIL alert=OrderMQConsumerLagHigh missing=team`、`RESULT: 2/4 alerts failed metadata gate`，RC=1；好规则 `all 4 alerts passed metadata gate`，RC=0。
- **B 规则回归单测**：阈值改坏后 `promtool test rules rules_test_regressed.yml` → `FAILED: alertname: CheckoutHighErrorRate, time: 30s, exp:[…] got:[]`，RC=1。
- **C 路由配置**：`amtool check-config alertmanager-bad.yml` → `FAILED: undefined receiver "oncall-pager" used in route`，RC=1。

## 浮动说明

- 实时链路的告警触发时间取决于 Prometheus 1s 抓取/评估周期和 `for` 时长，通知到达的墙钟时间会有秒级抖动；「不带抑制 2 条 / 带抑制 1 条」的计数稳定。
- `promtool test rules` 与静态检查是确定性的，重复执行输出逐字一致。
- 本示例用的是合成指标与 webhook 接收器，未接真实电话/IM 通道；真实 PagerDuty / Grafana OnCall 的通道未验证，正文明确标注这一边界。
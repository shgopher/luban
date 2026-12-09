# 50.5-alerting：告警（分级 / 症状 vs 原因 / runbook / 降噪）实验包

[50.5 告警（分级 / 症状 vs 原因 / runbook / 降噪）](../../../v2/L4-组件与技术/50-可观测性/50.5-告警.md) 的配套代码、配置、真实输出与 runbook 实例。

环境：macOS arm64、Go 1.27.1、Docker 29.9.2、`prom/prometheus:v3.5.0`、`prom/alertmanager:v0.28.1`，实测时间 2026-12-09。

| 目录 / 文件 | 是什么 | 验证状态 |
|---|---|---|
| `burnrate/main.go` | 原理层：燃烧率计算器，对比固定阈值与多窗口燃烧率 | ✅ `go run` 实跑 |
| `service/main.go` | 生产层：结算服务（被主动打坏），暴露 Counter / Histogram / Gauge | ✅ `go run` + Prometheus 抓取 |
| `loadgen/main.go` | 生产层：三台实例各 40 rps 的流量 | ✅ 实跑 |
| `notify/main.go` | Alertmanager webhook 接收端，统计「几次通知 / 每次几条」 | ✅ 实跑 |
| `prometheus/prometheus.yml` | 抓三台实例 + 自己，`alerting` 指向 Alertmanager | ✅ `promtool check config` |
| `prometheus/rules.yml` | 五条规则：快烧 / 慢烧 / 未来症状（磁盘）/ 指标消失 / 单机 down | ✅ `promtool check config` + 实跑 |
| `prometheus/rules_test.yml` | 规则单测：该响的响、不该响的不响 | ✅ `promtool test rules` SUCCESS |
| `alertmanager/alertmanager.yml` | 分组 + 抑制（`equal: [cluster]`）| ✅ `amtool check-config` + 实跑 |
| `alertmanager/alertmanager-ungrouped.yml` | 对照：分组键细到一条一个组 | ✅ 实跑（17 次通知） |
| `alertmanager/alertmanager-noinhibit.yml` | 对照：只分组、不抑制 | ✅ 实跑（5 次通知） |
| `alertmanager/alertmanager-bad-inhibit.yml` | 反例：抑制漏了 `equal`，吞掉异机房真故障 | ✅ 实跑（13 条被抑制） |
| `alertmanager/alertmanager-misroute.yml` | 反例：`severity="p0"` 写错，P0/P1 全进黑洞 | ✅ 实跑（hook 0 次，void 5 次） |
| `alertmanager/legacy-match.yml` | 版本坑：0.28 拒绝 root route 带 matcher | ✅ `amtool check-config` FAILED（真实报错） |
| `runbook/checkout-error-budget.md` | 一条 P1 告警的完整 runbook 实例 | ✅ 查询命令实跑 |
| `scripts/` | 起服务、压测、灌告警、降噪对照实验 | ✅ |

## 依赖与本机跑法

- Go 1.27（`go.mod` 钉 `client_golang` 1.25.0）
- Docker 29.9 + `prom/prometheus:v3.5.0` + `prom/alertmanager:v0.28.1`
- 端口：9200–9202（服务）、9300（webhook）、9090（Prometheus）、9093（Alertmanager）、9094–9099（对照实验用的临时 Alertmanager）

```bash
cd tools/examples/50.5-alerting
mkdir -p .cache
export GOMODCACHE=$PWD/.cache/gomodcache GOCACHE=$PWD/.cache/gobuild
go build -o .cache/service ./service
go build -o .cache/notify ./notify
go build -o .cache/loadgen ./loadgen

# 1) 原理层：不需要 Docker
go run ./burnrate

# 2) 生产层：三台实例 + webhook，另开一个终端
bash scripts/stack.sh

# 3) Prometheus 与 Alertmanager
docker run -d --name luban505-prom -p 9090:9090 \
  -v "$PWD/prometheus:/etc/prometheus" prom/prometheus:v3.5.0 \
  --config.file=/etc/prometheus/prometheus.yml --storage.tsdb.path=/tmp/prom --web.enable-lifecycle
docker run -d --name luban505-am -p 9093:9093 \
  -v "$PWD/alertmanager:/cfg" prom/alertmanager:v0.28.1 \
  --config.file=/cfg/alertmanager.yml --storage.path=/tmp/am

# 4) 灌流量；注入 100% 错误后约 2.5 分钟，P1 触发
bash scripts/load.sh
for p in 9200 9201 9202; do curl -s "localhost:$p/admin/err?rate=1.0"; done

# 5) 降噪对照实验（会反复重启临时 Alertmanager，约 3 分钟）
bash scripts/noise_experiment.sh

# 6) 规则与配置校验
docker run --rm -v "$PWD/prometheus:/etc/prometheus" --entrypoint promtool \
  prom/prometheus:v3.5.0 check config /etc/prometheus/prometheus.yml
docker run --rm -v "$PWD/prometheus:/etc/prometheus" --entrypoint promtool \
  prom/prometheus:v3.5.0 test rules /etc/prometheus/rules_test.yml
docker run --rm -v "$PWD/alertmanager:/cfg" --entrypoint amtool \
  prom/alertmanager:v0.28.1 check-config /cfg/alertmanager.yml
```

## 1. 原理层：固定阈值 vs 燃烧率

`go run ./burnrate` 真实输出：

```text
SLO 99.9%，错误预算 0.1%，快烧阈值 BR=14.4，慢烧阈值 BR=6，固定阈值=50 个错误/分

场景                       请求/分       错误/分       固定阈值           1h BR   5m BR   结论
低峰：10 个错误/分              100        10         不响    (10.00%) 100.0   100.0   P1：快烧，叫人
高峰：100 个错误/分             10000      100        响     (1.00%) 10.0    10.0    P2：慢烧，开单
高峰：5 个错误/分               10000      5          不响    (0.05%) 0.5     0.5     不告警
故障已停（82 分恢复）             10000      5          不响    (0.05%) 7.1     0.5     观察：长窗还背着旧账
```

读法：

- 第一行：低峰只有 100 请求/分，10 个错误看起来少，但已经是 10% 错误率，燃烧率 100 倍——固定阈值 50 **漏报**，这是半夜没人发现的原因之一。
- 第二行：高峰 100 个错误/分，绝对数过线，但错误率只有 1%，燃烧率 10 倍——固定阈值 **误报**，半夜把人叫起来看 CPU。
- 第四行：故障第 82 分钟已恢复，5 分钟窗口回落到 0.5 倍，但 1 小时长窗还背着旧账（7.1 倍）。多窗口要求「长窗和短窗同时超」才叫人，就是为了不追着已恢复的故障跑。

## 2. 生产层：Prometheus 3.5.0 + Alertmanager 0.28.1

### 2.1 可抄的服务与规则

服务的核心是「指标只描述用户可感知的结果」：`http_requests_total{route,code}` 和 `http_request_duration_seconds{route}` 是症状，进程内没有「数据库慢」这个指标。规则全文见 `prometheus/rules.yml`，快烧规则：

```yaml
- alert: CheckoutErrorBudgetBurnFast
  expr: |
    (sum(rate(http_requests_total{job="checkout", route="/checkout", code=~"5.."}[1h]))
      / sum(rate(http_requests_total{job="checkout", route="/checkout"}[1h]))) > 0.0144
    and
    (sum(rate(http_requests_total{job="checkout", route="/checkout", code=~"5.."}[5m]))
      / sum(rate(http_requests_total{job="checkout", route="/checkout"}[5m]))) > 0.0144
  for: 2m
```

`0.0144` 不是拍脑袋：99.9% 的 SLO 意味着错误预算 0.1%，14.4 倍燃烧率对应错误率 `14.4 × 0.1% = 1.44%`。

### 2.2 可验：规则、单测、真实触发

```text
$ promtool check config /etc/prometheus/prometheus.yml
Checking /etc/prometheus/prometheus.yml
  SUCCESS: 1 rule files found
 SUCCESS: /etc/prometheus/prometheus.yml is valid prometheus config file syntax

Checking /etc/prometheus/rules.yml
  SUCCESS: 5 rules found

$ promtool test rules /etc/prometheus/rules_test.yml
  SUCCESS
```

单测覆盖五件事：快烧在 `for: 2m` 之前不响、之后响；慢烧 5 分钟不响；单机 down 1 分钟后 P2；磁盘按斜率 4 小时写满；job 整体消失时 `absent()` 响。

实跑触发（2026-12-09，本机）：

```text
14:55:14  三台实例注入 100% 错误
14:55:52  CheckoutErrorBudgetBurnFast 进入 pending
14:57:52  状态变为 firing
14:57:41  Alertmanager 发出 1 次 webhook 通知（1 条告警）
```

从注入到告警落地约 **2 分半**，与 `for: 2m` 加上求值对齐相符。这条延迟就是 `for` 的代价，见第 4 节。

### 2.3 可退

- 规则改错：`curl -X POST localhost:9090/-/reload`，或回滚 `rules.yml` 后重载；Prometheus 保留旧规则直到重载成功。
- 告警太吵：`amtool silence add --duration=30m ...`，到期自动失效，不会「忘了关」。
- 路由/抑制改错：`amtool check-config` + 重启 Alertmanager；本实验每次都用全新容器，避免静默残留。

## 3. 降噪对照实验：17 条告警，四种配置

实验方法：不启动 12 个下游服务，直接向 Alertmanager 的 `/api/v2/alerts` 灌入「一次数据库故障」的扇出——1 条根因 P1、6 个下游服务各 2 条 P2（共 12 条）、3 台结算实例各 1 条快烧 P1、另一个机房 1 条独立的搜索 P2，共 **17 条**。分组和抑制是 Alertmanager 的行为，与告警从哪来无关；正文会写明这是模拟的下游告警。

`bash scripts/noise_experiment.sh` 真实输出：

```text
### 降噪对照实验（17 条告警：1 根因 + 12 下游 + 3 副本 + 1 异机房）
== ungrouped
hook: {"notifications": 17, "alerts": 17, "void": 0, ...}
state: {"active": 17}
== grouped
hook: {"notifications": 5, "alerts": 17, "void": 0, ...}
state: {"active": 17}
== inhibited
hook: {"notifications": 3, "alerts": 5, "void": 0, ...}
state: {"inhibited": 12, "active": 5}
== overinhibit
hook: {"notifications": 2, "alerts": 4, "void": 0, ...}
state: {"active": 4, "inhibited": 13}
== silenced
hook: {"notifications": 3, "alerts": 5, "void": 0, ...}
state: {"silenced": 12, "active": 5}
== misroute
hook: {"notifications": 0, "alerts": 0, "void": 5, ...}
```

| 配置 | 通知次数 | 打包的告警 | 读法 |
|---|---:|---:|---|
| `group_by: [alertname, instance, service]`，无抑制 | 17 | 17 | 一条告警一次通知：值班手机响 17 次 |
| `group_by: [alertname, cluster]`，无抑制 | 5 | 17 | 同名告警合并；但 12 条下游仍然各报各的（2 个 alertname × 6 服务被压成 2 条） |
| 分组 + `equal: [cluster]` 抑制 | 3 | 5 | 12 条下游 P2 被抑制，只剩根因、快烧、异机房真实 P2 |
| 分组 + 抑制但漏写 `equal` | 2 | 4 | **异机房的 `SearchLatencyHigh` 被吞**：少发 1 条，代价是真故障没人知道 |
| 分组 + 静默 `cluster="prod-a"` | 3 | 5 | 12 条被静默，P1 与异机房照常发 |
| 路由 `severity="p0"`（小写）| 0（hook）/ 5（void）| 0 | `amtool check-config` 说 SUCCESS，但 P0/P1 全进了黑洞接收端 |

> `run` 标签只用于把每次实验的通知分开统计，不影响分组与抑制。

## 4. 失败路径（都实跑过）

1. **抑制范围写错，吞掉真故障**：`equal` 漏写后，所有机房的 P2/P3 都被 prod-a 的 `DatabaseDown` 抑制。见上表第 4 行与 `alertmanager-bad-inhibit.yml`。
2. **路由匹配写错，告警静默丢失**：`severity="p0"` 与小写实际标签不匹配，配置校验通过、告警照常 active，但通知全进了默认黑洞接收端。见 `alertmanager-misroute.yml`。
3. **版本行为**：Alertmanager 0.28 不允许 root route 带 matcher，旧写法 `match:` 在 root route 上直接报错：

```text
$ amtool check-config /cfg/legacy-match.yml
Checking '/cfg/legacy-match.yml'  FAILED: root route must not have any matchers
amtool: error: failed to validate 1 file(s)
```

4. **`for` 的晚发现代价**：本实验注入到告警落地 2 分半（`for: 2m`）。单测里慢烧规则 `for: 10m` 在同样数据下第 5 分钟仍未 firing——`for` 每加一分钟，发现就晚一分钟，P1 的预算只有 43.2 分钟/月。

## 5. runbook 实例

[`runbook/checkout-error-budget.md`](runbook/checkout-error-budget.md) 是 `CheckoutErrorBudgetBurnFast` 的完整 runbook：告警含义与阈值、三条可直接复制的确认查询（本机真实返回已贴在文档里）、按顺序的止血动作（含预期效果 / 风险 / 回退）、根因定位入口、owner 与升级路径。

查询真实返回（错误率 35% 时）：

```text
5m 错误率：0.35252406509493667
按实例 5m 错误请求速率：c 3.3355928563278945 / b 3.322147651006712 / a 3.184553071969557
```

## 6. 边界与未验证

- 下游 12 条告警是 API 灌入的模拟扇出，不是 12 个真实服务；分组/抑制/静默的真实性不依赖来源，但「扇出规模」是设定的，正文不把它当实测。
- 未跑多副本 Alertmanager 集群（gossip）、未接真实电话/IM 通道；`hook` 与 `void` 是本地 webhook。
- 生产环境的 `kubectl` 回滚、摘流命令在 runbook 里标注为示意，未在本机验证。
- 实验窗口用 1h/5m 原尺寸，只压缩抓取间隔（2s）；真实环境 15s 抓取时，窗口和 `for` 要按比例放大。
- 所有查询结果会随 rate 窗口与抓取对齐在十几秒内漂移；正文引用的是其中一次运行。

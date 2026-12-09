# 50.6-dashboard：看板设计（决策先行 / 首屏六格 / 看板即代码）实验包

[50.6 看板设计](../../../v2/L4-组件与技术/50-可观测性/50.6-看板设计.md) 的配套代码、配置、真实输出与回退实验。

数值会随 rate 窗口与求值对齐漂移，下表是 2026-12-09 22:59 的一次基线运行。

环境：macOS arm64、Go 1.27.1、Docker 29.9.2、`grafana/grafana:11.3.0`、`prom/prometheus:v3.5.0`，实测时间 2026-12-09。

| 目录 / 文件 | 是什么 | 验证状态 |
|---|---|---|
| `gen/main.go` | 原理层：决策 → 面板 → JSON 的生成器 + 10 条设计规则 | ✅ `go run` 实跑，反例 9 处违规 |
| `service/main.go` | 生产层：结算服务，暴露 RED + 连接池 + 部署时间；可注入错误与延迟 | ✅ 3 实例实跑 |
| `grafana/dashboards/oncall.json` | 首屏 6 格，生成器产出 | ✅ 导入并逐格查询 |
| `grafana/dashboards/service.json` | 服务详情 9 格（含热图、TOP-N） | ✅ 导入并逐格查询 |
| `grafana/provisioning/` | 数据源 `prom-main` + 看板 provider | ✅ 文件变更 5 秒生效、UI 改被拒 |
| `prometheus/rules.yml` | 13 条 recording rule（速率 / 错误率 / 分位 / 饱和度 / 变更） | ✅ `promtool check rules` |
| `prometheus/rules_test.yml` | 口径单测：60 个 200 + 1 个 500 = 1/61 | ✅ `promtool test rules` SUCCESS |
| `scripts/up.sh` | 起 3 实例 + Prometheus + Grafana | ✅ |
| `scripts/verify.sh` | 设计规则 → 生成 → 规则校验 → 逐格查询 | ✅ |
| `scripts/verify_panels.py` | 读 dashboard JSON，逐格走 `/api/ds/query` 打印真实值 | ✅ |
| `scripts/down.sh` | 清理进程与容器 | ✅ |

## 跑法

```bash
cd tools/examples/50.6-dashboard
# 首次需要 Go 依赖：go mod download（本仓库可复用 50.5 示例包的 .cache/gomodcache）
bash scripts/up.sh          # 镜像：grafana/grafana:11.3.0、prom/prometheus:v3.5.0
bash scripts/verify.sh      # 约 20 秒，末尾打印两块看板的逐格真实查询

# 打开 http://localhost:3000（匿名 Admin），Luban 文件夹里两块看板
bash scripts/down.sh
```

端口：9210–9212（三个服务实例）、9090（Prometheus）、3000（Grafana）。

## 1. 原理层：决策合同与设计规则

```text
$ go run ./gen -scene oncall -out grafana/dashboards/oncall.json
场景 oncall：6 个决策 / 6 个面板
  ✓ 今天还能不能烧预算？                                     → 错误预算剩余
  ...
JSON：7082 字节  sha256:f76b89ec03f77541
```

反例一次触发 9 条规则并以退出码 1 拒绝生成：

```text
$ go run ./gen -demo bad
[违反 R1 场景图上限] oncall                       7 个面板 > 上限 6
...
共 9 处违反设计规则：拒绝生成（退出码 1）。
```

规则只查形式（场景上限、标题、单位、阈值、同源查询、决策合同），不判断决策选得对不对；这是它该有的边界。

## 2. 生产层：Grafana 11.3.0 + Prometheus 3.5.0

- 数据源与看板全部走文件 provisioning；`allowUiUpdates: false`，UI 保存返回 `400 Cannot save provisioned dashboard`。
- 改 dashboard 文件后 5 秒内生效；版本号由 provisioning 递增，可用 `/api/dashboards/id/2/versions` 查历史。
- 删除文件后 8 秒内看板从 `/api/search` 消失（`disableDeletion: false`）。

### 逐格真实查询（基线）

```text
$ python3 scripts/verify_panels.py grafana/dashboards/oncall.json
dashboard: 结算 · 值班首屏（6 格）  uid=luban-oncall  panels=6
id  title                        unit         series  首个值 / 错误
------------------------------------------------------------------------------
 1  错误预算剩余                       percent           1  96.95
 ...
```

### 失败路径（均已实跑）

| 动作 | 真实结果 |
|---|---|
| 面板 `datasource.uid` 改成不存在的 `prom-old` | 看板正常加载；查询返回 `HTTP 404 {"message":"Data source not found"}` |
| 放入带尾逗号的 dashboard JSON | 看板不出现在列表；Grafana 日志 `failed to load dashboard ... invalid character '}'` |
| 查询写成 `route:http_errors:ratio5mm` | HTTP 200，`frames[0].data.values = []`，面板显示 `No data` |
| UI / API 手改 provisioned 看板 | `400 {"message":"Cannot save provisioned dashboard"}` |

### 回退

1. 删文件：8 秒内看板消失。
2. `git revert` + 等 5 秒：看板恢复。
3. `docker rm -f` 整栈重建：示例包没有宿主机持久化目录，配置与看板从仓库 1:1 重建。

## 3. 边界

单机 Grafana、单副本 Prometheus、匿名 Admin，只用于验证 provisioning / 查询 / 失败路径 / 回退；没有验证多副本、权限、图片渲染。流量是合成的（约 190 req/s、基线错误率 0.01%），下钻 URL 里的 `/explore` 是占位。规模生产化时替换为 Grafana Cloud / Enterprise 或 Perses，但「决策合同、首屏上限、同源查询、单一写入入口」四条不变。

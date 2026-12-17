# 59.1-dora-metrics：DORA 五指标（原理版 + Prometheus 生产版）

[59.1 DORA 四指标](../../../v2/L5-工程效能/59-研发效能度量/59.1-DORA四指标.md) 的配套代码。
五个数：部署频率、变更前置时间（中位 / P85）、失败部署恢复时长（中位）、变更失败率、部署返工率。

样例数据：120 个提交、46 次部署（计划内 40、计划外 6、失败 4），窗口 2026-09-02 ~ 2026-09-24（3.2 周）。
`testdata/commits.tsv` 与 `testdata/deploys.jsonl` 是同一份数据的两种视图；`production/schedule.tsv` 把部署的 sha 记成「提交序号」，供生产版还原成真实 git 仓库。

## 原理版：102 行 Go 复算六个结果

```bash
cd tools/examples/59.1-dora-metrics
go run ./principle
```

输出（远程 Ubuntu 24.04.1 / Docker `golang:1.27.1-bookworm`，Go 1.27.1，原始回显 `production/raw/principle.txt`）：

```text
窗口 2026-09-02 ~ 2026-09-24（3.2 周）；提交 120，部署 46（计划内 40，计划外 6，失败 4）
部署频率 12.6/周 | 前置时间 中位 23.5h P85 64.0h | CFR 9% | 恢复 65m | 返工率 13%
```

`gofmt -l .` 无输出，`go vet ./...` 无输出。

## 生产版：自写 exporter + Prometheus v2.55.1

在装有 Docker 与 bash 的 Linux 机器上，于 `59.1-dora-metrics/` 目录执行：

```bash
# 1. 造真实 git 仓库（120 个提交，时间戳来自 testdata/commits.tsv）→ deploy.jsonl（46 条，sha 换成真 sha）
#    → 编译 exporter → 起 luban591-exporter + luban591-prom → 查 /metrics、targets、PromQL
bash production/run-remote.sh

# 2. 三条失败路径：同 sha 重发 / 漏写 recovered_at / 把计划外热修标成 planned
bash production/failures.sh

# 3. 可退：停 exporter → 重启恢复 → 删容器与网络（只删 luban591- 前缀）
bash production/rollback.sh
```

固定版本：`golang:1.27.1-bookworm`（Go 1.27.1、Git 2.39.5）、`prom/prometheus:v2.55.1`。端口只绑 `127.0.0.1`（Prometheus 19091、exporter 19101），容器与网络名以 `luban591-` 开头，临时数据在 `$WORK`（默认 `/tmp/luban591`）。

三个脚本都会把真实回显写进 `production/raw/`（验证用的原始输出也在其中）：

| 文件 | 内容 |
|---|---|
| `raw/environment.txt` | Ubuntu 24.04.1 LTS · Docker 29.10.2 · 两个镜像的 digest |
| `raw/principle.txt` | go1.27.1 · gofmt 空 · vet 空 · 原理版两行输出 |
| `raw/seed.txt` | git 2.39.5 · commits 120 · deploys 46 |
| `raw/production-run.txt` | `/metrics` 直出 + target `health=up` + PromQL 原始值与组合查询 `0.0869×12.608=1.096` |
| `raw/production-failures.txt` | 重发 12.888（`-dedupe` 5.658，原始 `-dedupe` 5.674）/ 漏记 60m 样本 3 / 改标记返工 0、频率 14.499 |
| `raw/production-rollback.txt` | 停 exporter `health=down` `up=0` `EMPTY` → 重启回 `12.608` → 残留 none |

目录：

```text
59.1-dora-metrics/
├── go.mod
├── principle/main.go            # 原理版：读 testdata 算五个数（102 行）
├── testdata/commits.tsv         # 120 行：sha<TAB>RFC3339 时间
├── testdata/deploys.jsonl       # 46 行：id/ts/sha/status/planned/recovered_at
└── production/
    ├── main.go                  # exporter：git log + deploy.jsonl → Prometheus 文本指标；-dedupe / -once
    ├── seed-repo.sh             # 造 120 个真实提交 → 按 schedule.tsv 写 deploy.jsonl
    ├── schedule.tsv             # 46 行施工单：id / ts / commit_index / status / planned / recovered_at
    ├── prometheus.yml           # scrape_interval 2s，job=dora → luban591-exporter:9101
    ├── run-remote.sh            # 造数 → 构建 → 起容器 → 查 targets / PromQL
    ├── failures.sh              # 三条失败路径（改 deploy.jsonl 副本，-once 跑同一二进制）
    ├── rollback.sh              # 可退演练 + 整段下线
    └── raw/                     # 远程真实输出
```

注意：

- `production/main.go` 每次抓取都全量重算（`git log` 全历史 + 读整个 `deploy.jsonl`）；适合演示与中小仓库，大仓库要加缓存。
- 采集失败（git 不存在、sha 不在历史里、jsonl 残缺）时 `/metrics` 返回 500，让 Prometheus 把 target 标成 down，而不是报 0。
- `testdata/` 与 `production/schedule.tsv` 是同一份构造数据集，工作窗口、部署条数、失败/计划外计数必须一致；改一份要同步改另一份。
- 手动在本地验证（有 Go 时）：`cd tools/examples/59.1-dora-metrics && go run ./principle`，输出应与上面两行逐字一致；不需要 Docker。
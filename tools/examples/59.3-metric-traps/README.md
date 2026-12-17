# 59.3 度量的陷阱：原理版与生产版示例

对应章节：[59.3 度量的陷阱（古德哈特定律）](../../v2/L5-工程效能/59-研发效能度量/59.3-度量的陷阱.md)

## 目录

- `principle/main.go`：51 行 Go 原理版，复算「报表缺陷 −12%、真实缺陷不变」。
- `production/`：Prometheus 2.54.1 告警规则与 `promtool test rules` 单元测试。
  - `rules.yml`：两条配对告警 + 一条配对指标缺失告警。
  - `rules_test.yml`：同源数据的正向测试与不误报测试。
  - `failure_missing_pair.yml`：失败路径 1，`changes_per_deploy` 消失时缺失告警必须响。
  - `run.sh`：检查配置、检查规则、跑单元测试。
  - `failures.sh`：演练缺失指标与阈值被放松两条失败路径。
  - `rollback.sh`：演练改坏规则后从备份恢复。
- `raw/`：远程 Ubuntu Docker 真实验证环境与 Go 原始回显。
- `production/raw/`：远程生产版正向、失败路径、回滚的原始回显。

## 跑法

原理版：

```bash
cd principle
go run main.go
```

本地没有 Go 时用远程/本地 Docker：

```bash
docker run --rm -v "$PWD":/work -w /work golang:1.27.1-bookworm sh -c "gofmt -l . && go run main.go"
```

生产版（需要 Docker 与 `prom/prometheus:v2.54.1` 镜像）：

```bash
cd production
bash run.sh
bash failures.sh
bash rollback.sh
```

## 真实输出（2026-12-17，远程 Ubuntu 24.04.1 LTS + Docker 29.10.2）

原理版输出见 `raw/principle-run.txt`，关键行：

```text
报表缺陷总数：120 -> 106（-12%）——只改口径
严重缺陷 S1+S2：48 -> 37（-23%）——S2 降级、S1 降级
逃逸缺陷：8 -> 12（+50%）——发布后才发现
重开缺陷：5 -> 8（+60%）——没修干净就关单
线上 P2 事故：2 -> 3（+50%）——藏问题的代价
独立审计缺陷：120 -> 120（+0%）——不参与考核
```

生产版正向输出见 `production/raw/production-run.txt`：

```text
Checking prometheus.yml
  SUCCESS: 1 rule files found
 SUCCESS: prometheus.yml is valid prometheus config file syntax
Checking rules.yml
  SUCCESS: 3 rules found
Unit Testing:  rules_test.yml
  SUCCESS
```

失败路径与回滚原始输出见 `production/raw/production-failures.txt` 和 `production/raw/production-rollback.txt`：阈值从 −10% 放松到 −90% 时 `promtool` 退出码为 1，从 `rules.yml.bak` 恢复后重新 `SUCCESS`。

## 哪些数会漂

- 镜像标签固定为 `golang:1.27.1-bookworm` 与 `prom/prometheus:v2.54.1`；镜像重建后 digest 可能变化，环境记录见 `raw/environment.txt`。
- 缺陷模型是演示数据，不是任何公司的实测；改一行百分比就会得到另一组结果，手算表要同步改。
- Prometheus 规则里的阈值（−10%、+20%、+50%、−40%）只服务于演示，生产阈值需要按你的历史波动和误报承受度重新标定。
- `promtool test rules` 的 `for: 0m` 是为了单测稳定；生产上通常需要更长的 `for` 来避开瞬时抖动。
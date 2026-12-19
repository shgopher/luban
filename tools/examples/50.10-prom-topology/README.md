# 50.10 Prometheus 生产拓扑示例

对应 [50.10 Prometheus 生产部署形态：高可用、远程写、联邦与 Kubernetes Operator](../../../v2/L4-组件与技术/50-可观测性/50.10-Prometheus生产部署形态.md)。

- `prom1.yml` / `prom2.yml`：两个 Prometheus 副本抓取同一组目标，`external_labels` 区分 `replica`，并 remote_write 到 VictoriaMetrics。
- `promfed.yml`：第三套 Prometheus 通过 `/federate` 拉取上游匹配的 `up|prometheus_build_info` 序列，`honor_labels: true`。
- `setup.sh` / `run.sh` / `raw.txt`：本地 Docker（obs50 网络）实测。镜像：`prom/prometheus:v3.5.0`、`victoriametrics/victoria-metrics:v1.127.0`。raw.txt 为真实 API 查询输出。
- 注意：VictoriaMetrics 默认 `-search.latencyOffset` 30 秒，刚写入的样本马上查可能为空，等 30 秒后再查（raw.txt 是等待后重跑结果）。

未实测边界：Thanos/Mimir 集群、Alertmanager 集群、Kubernetes SD 与 Prometheus Operator（本机无 K8s 集群），正文已明确标注。

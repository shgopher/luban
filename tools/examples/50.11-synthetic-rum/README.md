# 50.11 拨测与前端 RUM 示例

对应 [50.11 拨测与前端 RUM：从外部探针到真实用户](../../../v2/L4-组件与技术/50-可观测性/50.11-拨测与前端RUM.md)。

- `setup.sh`：在 obs50 网络启动 `prom/blackbox-exporter:v0.25.0`。
- `run.sh` / `raw.txt`：真实 HTTP 拨测输出：healthy 目标 `probe_success 1`、状态码 200、各 phase 耗时；未监听端口 `probe_success 0`、状态码 0。依赖 50.10 的 `obs50` 网络与 `prom1` 容器。
- 边界：未部署多地域探针，未接入真实前端 RUM SDK/浏览器埋点；正文的 RUM 部分为协议/指标设计和接入要点说明。

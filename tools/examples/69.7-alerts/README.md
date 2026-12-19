# 69.7-alerts：告警规则、去重抑制与处置闭环

对应正文：[v2/L4-组件与技术/69-物联网/69.7-告警规则、去重抑制与处置闭环.md](../../../v2/L4-组件与技术/69-物联网/69.7-告警规则、去重抑制与处置闭环.md)

两层演示：原理版是纯 Go 标准库的 15 个时间片模拟（阈值 `for-duration`、组合规则、去重 fingerprint、抑制、风暴合批、ack/close 状态机与复盘）；生产版是 Prometheus 2.55.1 规则评估 + Alertmanager 0.27.0 分组 / 去重 / 抑制 / 静默 + 自写 Go 告警服务（暴露指标、接 webhook、落事件台账并做 ack/close）。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：9 台设备 / 3 个网关 / 15 个时间片，三条规则 + 去重 + 抑制 + 风暴合批 + 处置闭环 |
| `app/main.go` | 生产版告警服务：`/metrics`、`/admin/mode`、`/webhook`、`/ack`、`/close`、`/incidents`、`/notifications` |
| `config/prometheus.yml` | Prometheus 抓取与 Alertmanager 地址配置 |
| `config/rules.yml` | 告警规则：`HighTemp`（>80 持续 2s）、`GatewayDown`（`==0` 持续 1s） |
| `config/alertmanager.yml` | Alertmanager 路由、分组、去重、抑制规则与 webhook 接收器 |
| `config/alertmanager-no-inhibit.yml` | 去掉 `inhibit_rules` 的回滚版本，用来演示配置退回滚 |
| `inspect.py` | 验证助手：抓取并打印 Prometheus / Alertmanager / 服务的 JSON 关键字段 |
| `run.sh` | 一键复现：起 Go 服务、Prometheus、Alertmanager，跑 A–G 七个阶段，自动清理 |
| `raw/00-env.txt` | 本轮环境与构建检查 |
| `raw/01-principle.txt` | 原理版真实回显 |
| `raw/02-prod.txt` | 生产版 A–G 全流程真实回显 |
| `raw/03-cleanup.txt` | 清理后残留为 0 |

## 复现

```bash
bash run.sh
```

脚本创建网络 `luban697-net` 与容器 `luban697-svc`、`luban697-prom`、`luban697-am`，宿主机端口只绑 `127.0.0.1:16971`、`16972`、`19090`、`19093`，全程约 90 秒；跑完自动删除容器、网络与临时配置。

## 关键回显

- 原理版：8 条告警、13 条通知（风暴合批 1 条省 3 条）、去重吞掉重复评估 8 次、抑制 1 次、人工操作被拒 3 次；A01 `closed`，A02–A08 `resolved`。
- 生产版 A/B：正常态 0 告警；`HighTemp/s-01` 经 `for=2s` 后 firing，只收到 1 条 webhook 通知；继续等 4 秒仍只有 1 条（`repeat_interval=1h`，去重生效）。
- 生产版 C：`hot_gw_down` 时 `GatewayDown/gw-01` firing，`HighTemp/s-01` 变为 `suppressed`，`inhibitedBy=['b4f628caf0d97ffd']`，只新增 1 条 GatewayDown 通知。
- 生产版 D：`storm` 时 `gw-03` 下 4 台设备同时超温，台账建 4 条事件但 webhook 只收到 1 条 `alerts=4` 的组通知（`group_by: [alertname, gateway]`）。
- 生产版 E：恢复后未确认直接关闭返回 `HTTP 409`，确认不存在的 `I-99` 返回 `HTTP 404`；老周确认 `I-01` 后关闭，生成复盘 `持续通知 2 次，确认人=老周，备注=现场复测正常`。
- 生产版 F：创建 `alertname=HighTemp` 静默后告警显示 `silencedBy`、台账不新增；删除静默后补发通知并新建 `I-07`。
- 生产版 G：reload 去掉 `inhibit_rules` 的配置后，`hot_gw_down` 下 `HighTemp` 不再被抑制，新增 `HighTemp` 通知（通知数 10、台账 9）；恢复原配置并 reload 后 `HighTemp` 重新变为 `suppressed`。
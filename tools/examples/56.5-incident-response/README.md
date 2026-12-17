# 56.5 事故响应：原理版与生产版示例

对应正文：[56.5 事故响应：从发现到恢复的五个动作](../../../v2/L5-工程效能/56-稳定性工程/56.5-事故响应.md)

目录结构：

- `principle/`：原理版，只用 Go 标准库，按示例阈值算事故分级与 S1 时间线（148 分钟、8 次更新、42400 笔失败）。
- `production/`：生产版，`prom/alertmanager:v0.27.0` + Go 事故编排器（`bot/main.go`）+ `alpine:3.20`，验证告警分组、路由错配、接收方宕机、静默与恢复。
- `raw/`：原理版本机与远程 Docker 的原始回显。
- `production/raw/`：生产版在远程 Ubuntu 24.04.1 + Docker 29.10.2 上的原始回显。

## 1. 原理版

前置：Go 1.24+（本机实测 Go 1.27.1 darwin/arm64，远程容器 Go 1.24.13 linux/amd64）。

```bash
cd principle
go run main.go
```

远程 Docker（输出与本机逐字一致）：

```bash
docker run --rm -v "$PWD":/w -w /w golang:1.24-alpine go run main.go
```

真实输出节选（完整见 `raw/01-principle-remote-docker.txt`）：

```text
== 分级（示例阈值）==
支付成功率 99.9%→90%     S1    必须  15 分钟   true    true      true  影响面/资损/燃烧率触顶
某地域错误率 5%          S2    必须  30 分钟   true    true      true  部分用户受影响或快速燃烧
推荐降级 1.5% 用户可感   S3    建议  60 分钟   false   false     true  可感知但可降级/慢烧
消息积压，用户无感       S4    不需要 120 分钟  false   false     false 无用户感知
订单表被误删             S1    必须  15 分钟   true    true      true  数据丢失/错乱

== S1 时间线（支付故障，10:02 发现）==
  发现→认领        目标  5 实际  6  超 1 分钟   （10:08）
  认领→宣布        目标  5 实际  9  超 4 分钟   （10:17）
  宣布→止血        目标 30 实际 38  超 8 分钟   （10:55）
  止血→确认恢复    目标 30 实际 95  超 65 分钟  （12:30）
  从发现到确认恢复：148 分钟，4 个阶段超时，按 15 分钟节奏更新 8 次
  影响：800 笔/分钟 × 53 分钟 = 42400 笔失败（止血后不再累积）
```

本机与远程 Docker 两份 raw 文件 `diff` 一致（除首行 `go version` 外）。改阈值时改 `classify` 里的数字重跑即可；示例阈值不是行业标准。

## 2. 生产版

前置：远程 Ubuntu 24.04.1（或任意 Linux），Docker 29.x，能拉取 `prom/alertmanager:v0.27.0` 与 `alpine:3.20`。

本机（macOS）先交叉编译 Linux 二进制，再连目录上传到远程：

```bash
cd production
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o bin/bot ./bot
# 上传时除 bot 外还要带上 alertmanager.yml、alertmanager-bad.yml、run-remote.sh
# 远程目录示例：/root/luban565-20261217/
chmod 644 alertmanager*.yml run-remote.sh
```

远程执行（脚本只创建/清理 `luban565-*` 容器与 `luban565-net`，不碰同机其它容器）：

```bash
cd /root/luban565-20261217
sh run-remote.sh
```

脚本会依次跑四个场景，并把原始回显写到 `raw/00-env.txt` ~ `raw/05-final-logs.txt`：

| 场景 | 动作 | 真实结果 |
|---|---|---|
| A 正常 | `routes test` critical；向 `/api/v2/alerts` 推 4 条 `service=payment` critical | `routes test` 输出 `incident-bot`；4 条告警合并成 `INC-20261217-001`（S1），日志出现三段通报与 3 条“重复告警并入” |
| B 路由错配 | 换 `alertmanager-bad.yml`（`severity="critcal"`） | `amtool check-config` 报 `SUCCESS`，但 `routes test` 输出 `blackhole`；`order` 告警在 Alertmanager 中 `state: active`，bot 未建单；改回并 `docker kill -s HUP` 后补建 `INC-20261217-002`，后续告警并入 |
| C 接收方宕机 | `docker stop luban565-bot` 后发 `service=inventory` critical | Alertmanager 日志 `Notify attempt failed, will retry later` / `Notify for alerts failed`（`lookup luban565-bot ... server misbehaving`）；告警仍 `active`；`docker start` 后补建 `INC-20261217-003`，`/data/incidents.jsonl` 续号 |
| D 静默与可退 | `amtool silence add ... service=cart --duration=2m` | 告警 `state: suppressed`，bot 日志 `service=cart` 计数 0；`amtool silence expire <ID>` 后补建 `INC-20261217-004` |

环境（`production/raw/00-env.txt`）：Ubuntu 24.04.1 LTS / 内核 6.8.0-48-generic / Docker 29.10.2 / Alertmanager 0.27.0（go1.21.7）/ alpine 3.20.10。

### 关键输出

```text
# 场景 A（01-normal.txt）
事故编排器启动 addr=:8080 data=/data/incidents.jsonl 已有事故=0
[08:25:27] 创建事故 INC-20261217-001 级别=S1 service=payment 告警数=1
【S1 事故】影响：40% 用户支付失败（10:02 起）｜当前动作：回滚 10:00 的发布｜下次更新：T+15 分钟
[08:25:27] 重复告警并入 INC-20261217-001 service=payment 告警数=4 alert=PaySuccessLow

# 场景 B（02-bad-route.txt）
Checking '/cfg.yml'  SUCCESS
blackhole
incident-bot

# 场景 C（03-receiver-down.txt）
Notify attempt failed, will retry later ... lookup luban565-bot on 127.0.0.11:53: server misbehaving
Notify for alerts failed ...
[08:26:21] 创建事故 INC-20261217-003 级别=S1 service=inventory 告警数=1

# 场景 D（04-silence-rollback.txt）
016791bc-b7e2-4d76-9967-b8a0680feba8
"state":"suppressed"
0
[08:26:48] 创建事故 INC-20261217-004 级别=S1 service=cart 告警数=1
```

## 3. 会漂的数字与边界

- 事故号里的日期来自容器运行当天（示例为 `20261217`）；换一天跑，编号日期会变，事故数量与 S1 结论不变。
- Alertmanager 日志的时间戳、goroutine 调用行号（`notify.go:848` 等）随版本/运行时刻变化；正文引用的是 0.27.0 的实际回显。
- `silence add` 返回的静默 ID 每次随机，`raw/04` 里的 `016791bc-...` 只是当次运行的值。
- 未验证边界：PagerDuty / incident.io 商业服务（缺账号与公网回调）、Prometheus 规则计算接入、短信/电话通知通道、真实工单与客服机器人对接。
- 第一次远程跑踩过的坑：`scp` 上传的 yml 权限为 0600，容器内进程读不到配置报 permission denied；脚本开头 `chmod 644 *.yml` 后正常。
- 运行结束脚本的 `trap` 会删掉 `luban565-am`、`luban565-bot` 与 `luban565-net`；上传目录与 `data/` 仍留在远程，确认不需要后手动删除。
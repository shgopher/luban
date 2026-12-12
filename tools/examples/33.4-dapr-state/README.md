# 33.4 Dapr 实测示例

## 环境

macOS arm64 + Docker Desktop 29.9.2；Dapr CLI **1.19.1** + Runtime **1.19.3**（`dapr init --runtime-version 1.19.3` 起 `dapr_redis:6`、`dapr_zipkin`、`dapr_placement`、`dapr_scheduler` 四个容器）。

macOS 上 `docker context` 是 `desktop-linux`，socket 在 `~/.docker/run/docker.sock`，所以所有 dapr 命令前要加：

```bash
export DOCKER_HOST=unix:///Users/shgopher/.docker/run/docker.sock
```

不设这个变量，`dapr init` 会报 `could not connect to docker`。

## 文件

| 文件 | 用途 |
|---|---|
| `app.go` | Go 业务进程：只有 HTTP 路由，没有 Redis/Kafka 客户端；`/dapr/subscribe` 声明订阅，`/orders` 收事件 |
| `statestore.yaml` / `pubsub.yaml` | 自定义组件（默认 `~/.dapr/components/` 已带同名组件，这两份用于说明格式） |
| `run.sh` | 一条命令复跑五步 |
| `raw.txt` | 全部命令的真实回显 |
| `principle/main.go` | 原理版：同一份 `placeOrder` 配进程内与假 sidecar 两套实现，`go run` 无需 Dapr |
| `principle/out.txt` | 原理版真实输出（`go run main.go` 留存） |

## 复跑

```bash
bash run.sh
```

原理版单独跑（不需要 Dapr、Docker）：

```bash
cd principle && go run main.go
```

## 读法

`raw.txt` 按「装 → 起 → 连 → 验 → 退 → 三条失败路径」排列：

- **起**：`dapr run` 同时起业务进程和 sidecar；`healthz` 返回 **204**（不是 200）。
- **连**：`POST/GET/DELETE /v1.0/state/statestore/foo` 返回 204 / 值 / 204；删除后再 GET 是 **204 + 空 body**，不是 404。服务调用 `GET /v1.0/invoke/inventory/method/reserve` 返回 inventory 的真实响应。
- **验**：`POST /v1.0/publish/pubsub/order.placed` → 业务进程 `/orders` 收到 CloudEvents 信封（`id`、`source`、`traceid` 都在），inventory 没订阅所以一条都没收到。
- **失败路径**：组件名写错 `ERR_STATE_STORE_NOT_FOUND`（400）；端口被占 `invalid configuration for HTTPPort`；Redis 挂掉 `ERR_STATE_SAVE ... connection refused`（500），重启后立刻恢复 204。
- **退**：sidecar 一停，3500 立刻 `Connection refused`，另一个 sidecar 3501 仍 204。

**沙箱说明**：本机沙箱禁用 `ps`，`dapr list` 和 `dapr stop` 都枚举不到进程（真实输出是 `No Dapr instances found.`）；`raw.txt` 用 `pgrep` + `kill` 验同一件事。你自己的终端不受这个限制，正常用 `dapr list` / `dapr stop --app-id` 即可。

`run.sh` 结束时会清理它启动的进程，但**不会**执行 `dapr uninstall --all`——四个默认容器留着，避免误删你已有的 Dapr 环境。要彻底删除，手动执行 `dapr uninstall --all`。

# 69.1-access：设备接入与协议（MQTT / CoAP）实测

对应正文：[69.1 设备接入与协议 (MQTT / CoAP)](../../../v2/L4-组件与技术/69-物联网/69.1-设备接入与协议.md)

在一台 Ubuntu 24.04.1 远程服务器的 Docker 里起两台 Alpine 3.20 容器：`luban691-mqtt` 装 `mosquitto=2.0.18-r0`，`luban691-coap` 装 `libcoap=4.3.4a-r0`。把会话补发、QoS 0 离线不补、retain、CoAP 短报文与 Observe、认证/ACL 失败路径和配置回滚各跑一遍，原始回显在 `raw/`。

## 目录

| 文件 | 作用 |
|---|---|
| `setup.sh` | 建网络、起两台容器、按固定版本装包、启动 broker 与 CoAP 服务（端口只绑 `127.0.0.1`） |
| `run.sh` | 写 `raw/00-env.txt`、`raw/01-principle.txt`、`raw/02-mqtt-session.txt`、`raw/03-coap.txt` |
| `fail.sh` | 开关认证与 ACL 的失败路径 + 回滚，写 `raw/04-auth-failures.txt`、`raw/05-rollback.txt` |
| `teardown.sh` | 删容器与网络，写 `raw/06-cleanup.txt` |
| `principle/main.go` | 原理版：内存模拟 clean session / 离线排队 / QoS 取小 / retain，`go run .` 可跑 |
| `raw/00-env.txt` | 远程服务器与容器内版本 |
| `raw/01-principle.txt` | 原理版真实输出 |
| `raw/02-mqtt-session.txt` | MQTT 基础收发、会话、QoS 0/1、retain |
| `raw/03-coap.txt` | CoAP GET/4.04/timeout/Observe |
| `raw/04-auth-failures.txt` | 匿名/错密码被拒、ACL 拒写与拒订、同 clientId 互踢 |
| `raw/05-rollback.txt` | 恢复匿名配置后的回滚验证 |
| `raw/06-cleanup.txt` | 清理结果 |

## 跑法

```bash
# 远程主机上（Docker 可用）
bash setup.sh
bash run.sh
bash fail.sh
bash teardown.sh

# 原理版也可以单独跑（不需要 broker）
docker run --rm -v "$PWD/principle:/app" -w /app golang:1.24.5-alpine sh -c 'go run .'
```

## 环境与版本（钉死）

- Ubuntu 24.04.1 内核 `6.8.0-48-generic x86_64`，Docker 29.10.2，1 核 / 约 1.9 GB 内存
- `alpine:3.20` 容器内 `mosquitto=2.0.18-r0`、`mosquitto-clients=2.0.18-r0`、`libcoap=4.3.4a-r0`
- 原理版：`golang:1.24.5-alpine`，`go version go1.24.5 linux/amd64`
- 端口：宿主机 `127.0.0.1:11883 -> 容器 1883/tcp`、`127.0.0.1:15683 -> 容器 5683/udp`

## 关键读数

- 原理版：`cmd-a` / `cmd-b`（QoS 1）只给 `gw-persist` 入队；`gw-clean` 丢（会话没保留）；`gw-q0` 丢（有效 QoS=0）。重连后 `gw-persist` 补发 2 条，三台都拿到 retain 的 `on`。
- MQTT 会话：`clean session=false` 的 `gw-1001` 重连收到离线 `{"op":"reboot"}`；`clean session=true` 的 `gw-2002` 重连收不到；`QoS 0 + 会话保留` 收不到，`QoS 1 + 会话保留` 能收到。
- retain：新订阅 `dev/3003/state` 立刻拿到 `{"on":true}`。
- CoAP：CON GET `/time` 请求 17 字节、响应 24 字节；不存在资源回 `4.04 Not Found`；对端没起服务时打印 `timeout`；Observe 通知为 CON（`Observe:2/3/4`）且客户端回 ACK，结束时发 `Observe:1` 退订。
- 认证失败：匿名与错密码都拿到 `CONNACK (5)` + `not authorised`（rc=5）；ACL 拒写时客户端仍 `rc=0`，broker 日志是 `Denied PUBLISH`；ACL 拒订时客户端 `Timed out`（一条收不到），换有权限的凭据能收到；同 clientId 后连的触发 `already connected, closing old connection`。
- 回滚：把 `/tmp/mosquitto.conf.bak` 拷回并重启后，匿名发布 `rc=0`。

## 会漂的数

- `i:` 消息 ID、`{01}` token、`Request-Tag` 每次运行都变；`Dec 18 ...` 时间戳随运行时间变。
- Go 原理版输出固定，不随运行变化。
- `mosquitto_sub -W 2` 的超时退出码是 `27`，`Timed out` 是它在没收到消息时的正常输出，不是报错。
- 首次 `docker exec ... apk add` 需要联网下载包，耗时随网络波动。

## 与 69.0 的分工

[69.0 MQTT 上手](../../69.0-mqtt-basics/README.md) 用 EMQX 5.8.4 走「装 → 起 → 连 → 验 → 退」并看 `-d` 报文；这里只做接入层关心的判定：会话补不补、retain 与影子的边界、CoAP 的确认与 Observe、认证/ACL 失败长什么样、以及怎么退。两边的 QoS 报文细节不重复验证。

## 清理

`teardown.sh` 删除 `luban691-mqtt`、`luban691-coap` 与 `luban691-net`，`raw/06-cleanup.txt` 留清理回显。`alpine:3.20` 与 `golang:1.24.5-alpine` 是远程已有基础镜像，未删；远程 `/tmp/luban691` 在验收后已删除。
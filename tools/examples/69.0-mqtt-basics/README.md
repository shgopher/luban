# 69.0 MQTT 上手：连接、发布订阅与 QoS

对应正文：[69.0 MQTT 上手](../../../v2/L4-组件与技术/69-物联网/69.0-MQTT上手.md)

在一台 Ubuntu 24.04.1 上用 `emqx/emqx:5.8.4` 把「装 → 起 → 连 → 验 → 退」跑一遍：QoS 0/1/2 的报文差别、QoS 取小、通配符、保留消息、遗嘱、Go 客户端与持久会话，再加五条失败路径和一条认证加固。

## 目录

| 文件 | 作用 |
|---|---|
| `setup.sh` | 起单节点 broker：端口只绑 `127.0.0.1`，数据挂 `mqtt690-data` 卷 |
| `connect.sh` | 连：客户端 `-d` 看 CONNACK，broker 侧看 `listeners` / `clients list` |
| `run.sh` | 验 1–6：QoS 报文、取小、通配符、保留、遗嘱、Go 客户端离线队列 |
| `fail.sh` | 五条失败路径：端口、通配符、`$SYS` 被拒、报文超限、clientId 互踢 |
| `auth.sh` | 开密码认证 → 错密码被拒 → 删认证器回退 |
| `retained-ram.sh` | 保留消息默认 `storage_type=ram`，重启后消失 |
| `retained-durable.sh` | 另起一台 `storage_type=disc` 的容器（端口 21883），同样动作重启后仍在 |
| `teardown.sh` | 停容器、删卷、确认 1883/18083 释放 |
| `principle/main.go` | 原理版：内存版 broker，`go run .` 即可，不依赖真 broker |
| `device/main.go` | 生产版 Go 客户端：连接、遗嘱、订阅、发布、持久会话 |
| `raw.txt` | 上面每个脚本的真实回显原文 |
| `principle-raw.txt` | 原理版的真实输出 |

## 跑法

```bash
# 0) 前置：Docker、mosquitto 客户端、Go
apt-get install -y mosquitto-clients

# 1) 原理版（不需要 broker）
cd principle && go run . | tee ../principle-raw.txt && cd ..

# 2) 起 broker
bash setup.sh

# 3) 连 + 六段验证
bash connect.sh
bash run.sh

# 4) 失败路径与认证
bash fail.sh
bash auth.sh

# 5) 保留消息的两种存储（会各重启一次容器，约 1 分钟）
bash retained-ram.sh
bash retained-durable.sh

# 6) 退
bash teardown.sh
```

## 环境与版本（钉死）

- Ubuntu 24.04.1 LTS / x86_64 / 1 核 / 1.9 GB
- Docker 29.10.2
- `emqx/emqx:5.8.4`（单节点，`EMQX_NODE__NAME=emqx@127.0.0.1`）
- `mosquitto_pub` / `mosquitto_sub` 2.0.18
- Go 1.24.5 + `github.com/eclipse/paho.mqtt.golang` v1.5.0

## 会漂的数

- **启动时长**：冷启动到 `emqx_ctl status` 报 started，本机 40 秒左右；1 核机器上首次拉镜像还要另算一分钟。
- **确认耗时**：`device` 打印的 `确认耗时` 是回环上的 PUBACK 往返，从几百微秒到十几毫秒都会跳（1 核机器忙时更高）；它只用来证明「确实等了一次确认」，不是性能基准。
- **`uptime` / `current_conn` / `clients list`**：随重启和残留会话变化。`retained-ram.sh` 与 `retained-durable.sh` 各重启一次容器，所以第 6、7 段的数字与前面不同。
- **端口**：主容器用 1883 / 18083，`retained-durable.sh` 的对照容器用 21883，两者不冲突。

## 两个环境注意

1. **共享服务器上的容器可能被外部脚本停掉。** 本次实测期间遇到过容器被 `docker stop`、其他实验容器被 `SIGKILL`（`Exited (137)`）的情况；脚本都按「先 `docker start` 再跑」设计，重跑即可。自己的机器上不会有这个问题。
2. **容器里 `emqx_ctl` 与 `emqx ctl` 都可正常执行 `status`**（2026-12-18 在 EMQX 5.8.4 上复测）；脚本统一用 `emqx_ctl`（下划线）。

## 与 43.11 的分工

43.11 讲协议字节、单连接成本、十万连接与重连风暴，量过三种 QoS 的耗时和离线队列 1000 条的上限；这里只做「装起来、连上去、把每个动作的回显留下」，不重复压测与容量结论。

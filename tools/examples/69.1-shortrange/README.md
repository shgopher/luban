# 69.1-shortrange：短距与低功耗协议（BLE / LoRaWAN / Zigbee / Matter）

对应正文：[v2/L4-组件与技术/69-物联网/69.1-设备接入与协议.md](../../../v2/L4-组件与技术/69-物联网/69.1-设备接入与协议.md) 的 `## 短距与低功耗协议：BLE / LoRaWAN / Zigbee / Matter` 一节。

两层演示：原理版是纯 Go 标准库的 LoRaWAN 空气时间（Semtech 公式）+ 占空比 + 库仑耗电账，以及 BLE 连接间隔耗电对比；生产版是自写的协议网关程序（Go 标准库实现 AES-CMAC、LoRaWAN 1.0.x MIC 校验与解密、BLE AD 解析、Zigbee ZCL Report 解析、最小 MQTT 客户端），经 Mosquitto 2.0.18 桥接为统一主题。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：LoRaWAN SF7/SF9/SF12 的 ToA、占空比、续航；BLE 1s/10s/30s 连接间隔的耗电与续航 |
| `gateway/main.go` | 生产版：协议网关，`-mode=bridge` 解析并发布，`-mode=shadow` 只记录不发布 |
| `run.sh` | 一键复现：Go 容器跑原理版 + `alpine:3.20` 里装 `mosquitto=2.0.18-r0` 做 broker，自动清理 |
| `raw/00-env.txt` | 本轮环境 |
| `raw/01-principle.txt` | 原理版真实回显 |
| `raw/02-bridge.txt` | 网关 bridge 模式回显 + 订阅端收到的 5 条消息 |
| `raw/03-shadow.txt` | 网关 shadow 模式回显（`published=0`，订阅端 `Timed out`） |
| `raw/04-cleanup.txt` | 清理后残留为 0 |

## 复现

```bash
bash run.sh
```

脚本创建网络 `luban691s-net` 与容器 `luban691s-mosq`（端口只绑 `127.0.0.1:11884`），结束后删除容器、网络与临时文件。

## 关键回显

- LoRaWAN EU868 125 kHz / CR 4/5（20 B 载荷）：SF7 `ToA=56.6 ms`，1% 占空比 10.6 条/分钟（636 条/小时），96 条/天 0.108 mAh/天 → 35.4 年；SF9 `185.3 ms` → 3.2 条/分钟、0.246 mAh/天 → 15.6 年；SF12 `1318.9 ms` → 0.5 条/分钟、1.455 mAh/天 → 2.6 年。
- BLE 每次事件 3 ms@15 mA + 基线 0.02 mA：1 s 间隔 86,400 次/天 → 1.560 mAh/天 → 2.5 年；10 s → 0.588 → 6.5 年；30 s → 0.516 → 7.4 年。
- 网关 bridge 模式：BLE 广播 `0201060a094c6f636b2d3130303105ff4c006401` 解出 `name=Lock-1001 battery=100 door=1`；坏 AD `0201069909` 被拒（长度越界）。
- LoRaWAN 32 B 帧 MIC `78511ee2` 校验通过，明文载荷 `{"t":23.5,"door":1}`；改 1 bit 后帧 MIC 不变、期望 `cc0ddf47`，被丢弃并桥接到 `iot/lora/gw-01/drop`。
- Zigbee ZCL `182a0a000021fa00` 解析 `cluster=0x0402 attr=0x0000 value=250`（25.0℃）。
- 占空比预算：SF7 单帧 56.6 ms、1 小时 36,000 ms 预算 → 700 次尝试放行 636、拒绝 64，用掉 35,982.3 ms。
- shadow 模式 `published=0`，订阅端 4 秒无消息（`Timed out`）。

> 边界：Matter 基于 Thread / Wi-Fi 与证书设备认证，本环境没有 Thread 硬件与 Matter 配网环境，未实测；正文按规范做机制与边界说明，不声称实测。
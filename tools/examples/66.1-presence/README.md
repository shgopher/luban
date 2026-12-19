# 66.1-presence：在线状态 presence 与输入中

对应正文：[v2/L4-组件与技术/66-即时通信与音视频/66.1-长连接网关.md](../../../v2/L4-组件与技术/66-即时通信与音视频/66.1-长连接网关.md) 的「在线状态 presence 与输入中」小节。

两层演示：原理版手算多设备心跳过期、聚合状态与输入中节流；生产版用 Redis 8.10.2 的 ZSET（score=过期毫秒时间戳）+ Lua 原子聚合去重。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：phone/pad 心跳、过期、聚合 offline、输入中 5 次事件节流成 3 次广播、群聊推送成本 |
| `code/deploy_check.sh` | 生产版验证脚本（宿主机跑，需要 `redis-cli`） |
| `code/hb.lua` | 心跳 + 清理过期 + 聚合 + 状态变化检测 Lua |
| `raw/00-principle-docker.txt` | `golang:1.27.1-bookworm`（`--network none`）跑原理版的真实输出 |
| `raw/01-prod-redis.txt` | `redis:8.10.2` 跑 `deploy_check.sh` 的完整回显 |
| `raw/02-env.txt` | 本轮实测环境 |

## 复现

```bash
bash run.sh
```

脚本起 `luban661p-redis`（`127.0.0.1:16391`），跑完清理。
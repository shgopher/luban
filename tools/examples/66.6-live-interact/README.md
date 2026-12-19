# 66.6-live-interact：互动直播——弹幕、送礼与连麦

对应正文：[v2/L4-组件与技术/66-即时通信与音视频/66.6-流媒体处理.md](../../../v2/L4-组件与技术/66-即时通信与音视频/66.6-流媒体处理.md) 的「互动直播：弹幕、送礼与连麦」小节。

两层演示：原理版手算弹幕限流合批、送礼幂等与连麦麦位；生产版用 Redis 8.10.2 的 Lua 跑通滑动窗口弹幕、礼物幂等扣款 + 榜单 + 账本、连麦麦位。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：500→200 条弹幕、g1 重试 3 次只扣一次、5 个申请争 3 个麦位 |
| `code/deploy_check.sh` | 生产版验证脚本（宿主机跑，需要 `redis-cli`） |
| `code/danmaku.lua` | 弹幕滑动窗口限流 Lua |
| `code/gift.lua` | 送礼幂等扣款 + 榜单 + 账本 Lua |
| `code/host.lua` | 连麦麦位状态机 Lua |
| `raw/00-principle-docker.txt` | `golang:1.27.1-bookworm`（`--network none`）跑原理版的真实输出 |
| `raw/01-prod-redis.txt` | `redis:8.10.2` 跑 `deploy_check.sh` 的完整回显 |
| `raw/02-env.txt` | 本轮实测环境 |

## 复现

```bash
bash run.sh
```

脚本起 `luban666i-redis`（`127.0.0.1:16392`），跑完清理。
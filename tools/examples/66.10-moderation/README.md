# 66.10-moderation：IM 内容安全与合规存档

对应正文：[v2/L4-组件与技术/66-即时通信与音视频/66.10-IM内容安全与合规存档.md](../../../v2/L4-组件与技术/66-即时通信与音视频/66.10-IM内容安全与合规存档.md)

两层演示：原理版演示审核分流、滑动窗口反垃圾、举报工单、哈希链证据与留存 / E2EE 边界；生产版用 Redis 8.10.2 跑通队列（Streams + 消费组）、滑动窗口 Lua、工单、哈希链篡改检测、TTL 留存与 shadow/enforce 回退。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：5 条消息的审核分流、h1/h2/h3 哈希链、篡改检测、180 天留存与 legal_hold |
| `code/deploy_check.sh` | 生产版验证脚本（宿主机跑，需要 `redis-cli` 与 `openssl`） |
| `code/ratelimit.lua` | 滑动窗口反垃圾 Lua |
| `raw/00-principle-docker.txt` | `golang:1.27.1-bookworm`（`--network none`）跑原理版的真实输出 |
| `raw/01-prod-redis.txt` | `redis:8.10.2` 跑 `deploy_check.sh` 的完整回显 |
| `raw/02-env.txt` | 本轮实测环境 |

## 复现

```bash
bash run.sh
```

脚本起 `luban6610-redis`（`127.0.0.1:16390`），跑完清理。
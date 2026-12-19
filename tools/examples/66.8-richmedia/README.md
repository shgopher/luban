# 66.8-richmedia：富媒体消息与文件传输

对应正文：[v2/L4-组件与技术/66-即时通信与音视频/66.8-富媒体消息与文件传输.md](../../../v2/L4-组件与技术/66-即时通信与音视频/66.8-富媒体消息与文件传输.md)

两层演示：原理版手算一个 10,000,000 字节文件的分片、断点续传、重复上传幂等、合并校验与类型校验；生产版用 Redis 8.10.2 存上传会话与分片表，用 nginx 1.26-alpine 做对象分发层（Range、缓存头、416）。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：3 片上传、断线续传 2 片、重传幂等、合并 hash 校验、消息引用 129 B、魔数校验 |
| `code/deploy_check.sh` | 生产版验证脚本（宿主机跑，需要 `redis-cli` 与 `curl`） |
| `code/put_part.lua` | 分片写入幂等 / 冲突检测 Lua |
| `code/nginx.conf` | nginx 对象分发配置（Cache-Control、nosniff） |
| `raw/00-principle-docker.txt` | `golang:1.27.1-bookworm`（`--network none`）跑原理版的真实输出 |
| `raw/01-prod-redis.txt` | Redis 8.10.2 + nginx 1.26-alpine 的完整回显 |
| `raw/02-env.txt` | 本轮实测环境 |

## 复现

```bash
bash run.sh
```

脚本起 `luban668-redis`（`127.0.0.1:16388`）与 `luban668-nginx`（`127.0.0.1:39088`），跑完清理容器与 `/tmp/luban668-html`。
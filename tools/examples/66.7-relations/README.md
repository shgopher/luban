# 66.7-relations：关系链与通讯录

对应正文：[v2/L4-组件与技术/66-即时通信与音视频/66.7-关系链与通讯录.md](../../../v2/L4-组件与技术/66-即时通信与音视频/66.7-关系链与通讯录.md)

两层演示：原理版是纯 Go 标准库的双向边 / 备注 / 拉黑 / HMAC 通讯录匹配手算程序；生产版用 Redis 8.10.2 跑通同一组操作与两条失败路径。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：u1/u2 加好友、u2 备注、u1 拉黑、u3 通讯录匹配、删好友与半写修复 |
| `code/deploy_check.sh` | 生产版验证脚本（宿主机跑，需要 `redis-cli`） |
| `code/block.lua` | 拉黑 + 改关系状态的原子 Lua 脚本 |
| `raw/00-principle-docker.txt` | `golang:1.27.1-bookworm`（`--network none`）跑原理版的真实输出 |
| `raw/01-prod-redis.txt` | `redis:8.10.2` 跑 `deploy_check.sh` 的完整回显 |
| `raw/02-env.txt` | 本轮实测环境 |

## 复现

```bash
bash run.sh
```

脚本会起临时容器 `luban667-redis`（只绑 `127.0.0.1:16387`），跑完 `docker rm -f` 清理，并检查无残留容器。
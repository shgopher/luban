# 66.5-group：群聊与消息扩散

对应正文：[v2/L4-组件与技术/66-即时通信与音视频/66.5-群聊与消息扩散.md](../../../v2/L4-组件与技术/66-即时通信与音视频/66.5-群聊与消息扩散.md)

两层演示：原理版是纯 Go 标准库的 4 成员 / 3 消息手算程序；生产版用 Redis 8.10.2 跑通群时间线、收件箱、已读聚合与回退。

## 目录

| 路径 | 说明 |
|---|---|
| `principle/main.go` | 原理版：4 个成员、3 条消息，手算并打印 W/H/R 的命令数、持久化记录数、幂等重放与读放大 |
| `code/` | 基准与生产验证脚本：`deploy_check.sh`、`read.lua`、`fanout.go` 等 |
| `raw/00-principle-docker.txt` | 远程 Ubuntu Docker / `golang:1.27.1-bookworm`（`--network none`）跑原理版的回显 |
| `raw/01-prod-redis.txt` | 远程 Ubuntu Docker / `redis:8.10.2` 容器跑 `deploy_check.sh` 的完整回显 |
| `raw/02-env.txt` | 本轮实测环境（Linux 6.8 / x86_64 / 1 核 / 1968 MB / Docker 29.10.2 / Redis 8.10.2） |
| `raw/03-cleanup-remote.txt` | 远程验证后的清理记录（容器、临时目录、本次拉取镜像的残留检查） |
| `raw/05-memmap.txt` | `MEMORY USAGE` 口径的收件箱、群时间线与已读集合内存实测 |
| `raw/10-A1-n1000-m1000.txt` … `raw/30-C-hot.txt` | 写扩散 / 读扩散 / 混合、设备数、读放大、端到端、推送批量、已读聚合、热点混部的原始输出 |

## 原理版（不依赖 Redis）

```bash
cd principle
docker run --rm --network none -v "$PWD":/w -w /w golang:1.27.1-bookworm \
  sh -c 'GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'
```

核心读数：W=21 条命令 / 15 条持久化记录，H=9 / 3，R=3 / 3；重放 m2 后 u1 收件箱仍 3 条；每人上线补齐（G=3）W 4 次读、R 12 次读，读放大 3.0x。

## 生产版（Redis 8.10.2）

先起一个临时 Redis 容器（钉死版本，只绑本机）：

```bash
docker run -d --name luban665-redis -p 127.0.0.1:16385:6379 redis:8.10.2 \
  redis-server --save '' --appendonly no
until docker exec luban665-redis redis-cli ping >/dev/null 2>&1; do sleep 0.2; done
docker run --rm --network host -v "$PWD/code":/w -w /w redis:8.10.2 \
  bash -c 'bash deploy_check.sh'
```

`deploy_check.sh` 覆盖：群元数据、`tl:g1` 时间线、收件箱裁剪 + TTL、`join_seq`、Lua 已读去重聚合、策略开关与回滚、两条失败路径（`WRONGTYPE`、回滚漏 `join_seq`）。

跑完清理：

```bash
docker rm -f luban665-redis
```

## 基准（可选）

```bash
docker run --rm --network host -v "$PWD/code":/w -w /w golang:1.27.1-bookworm \
  sh -c 'go mod download && go build -o s665 . && ./s665 -mode fanout -strategy w -n 1000 -p 0.5 -m 1000'
```

完整的实验流水见 `code/run_all.sh`（macOS 本机版）；`raw/` 中的最终数字均来自远程 Ubuntu Docker。基准机的 load average 约 14–15（单核共享），延迟数字只作相对量级，命令数、条目数与 `MEMORY USAGE` 读数不受影响。
# 66.3-sync：多端同步

[66.3 多端同步](../../../v2/L4-组件与技术/66-即时通信与音视频/66.3-多端同步.md) 的配套代码（Go + Redis + MySQL）。

- `code/principle/main.go`：原理版，70 行，无外部依赖（每设备游标 + 连续前缀 + 已读 max）
- `code/sim/main.go`：实验 A，确定性随机模拟（3 设备 × 3 会话，10,000 条消息）
- `code/proto/main.go`：实验 B，三种同步协议对比（只推 / 只拉 / 推叫醒 + 拉补全）
- `code/cost/main.go`：实验 C，全量 vs 增量的字节、耗时与弱网折算
- `code/syncapi/main.go`：生产版同步 API（快照 / 增量 / 已读 max / 游标过期 / 踢设备 / 限流）
- `code/mysql/schema.sql`：生产版消息表（按 `conv_id` 分区）
- `code/redis-demo.sh`、`code/syncapi/demo.sh`：手工演示脚本
- `raw/`：远程 Ubuntu Docker 实测的原始输出

## 环境

- 远程 Ubuntu 24.04（x86_64，1 核 1.9 GiB 共享主机），Docker 29.10.2
- Go：`golang:1.27.1-bookworm`（`go1.27.1 linux/amd64`）
- Redis：`redis:8.10.2`
- MySQL：`mysql:8`（实际版本 8.4.13）

## 跑法（Docker）

```bash
# Go 示例（在 code/ 目录里）
docker run --rm -v "$PWD/code:/src" -w /src golang:1.27.1-bookworm sh -c 'go run ./principle'
docker run --rm -v "$PWD/code:/src" -w /src golang:1.27.1-bookworm sh -c 'go run ./sim'
docker run --rm -v "$PWD/code:/src" -w /src golang:1.27.1-bookworm sh -c 'go run ./proto'
docker run --rm -v "$PWD/code:/src" -w /src golang:1.27.1-bookworm sh -c 'go run ./cost'

# Redis 8.10.2（端口 16383；演示关闭持久化）
docker run -d --rm --name luban663-redis -p 127.0.0.1:16383:6379 redis:8.10.2 \
  redis-server --port 6379 --save '' --appendonly no
docker exec luban663-redis redis-cli -p 6379 PING

# 同步 API（端口 18103；容器共享宿主网络）
docker run --rm --network host -v "$PWD/code:/src" -w /src golang:1.27.1-bookworm sh -c 'go run ./syncapi'
# 另开终端执行 code/syncapi/demo.sh

# MySQL 8.4.13（端口 13306）
docker run -d --rm --name luban663-mysql -p 127.0.0.1:13306:3306 \
  -e MYSQL_ALLOW_EMPTY_PASSWORD=yes -e MYSQL_DATABASE=im mysql:8 \
  --character-set-server=utf8mb4 --innodb-buffer-pool-size=64M
docker exec -i luban663-mysql mysql -uroot im < code/mysql/schema.sql
```

## 原始输出

- [raw/principle.txt](raw/principle.txt)
- [raw/exp-a-sim.txt](raw/exp-a-sim.txt)
- [raw/exp-b-proto.txt](raw/exp-b-proto.txt)
- [raw/exp-c-cost.txt](raw/exp-c-cost.txt)
- [raw/exp-d-api.txt](raw/exp-d-api.txt)
- [raw/exp-e-redis.txt](raw/exp-e-redis.txt)
- [raw/mysql.txt](raw/mysql.txt)

## 浮动说明

- 计数类读数（投递、去重、乱序、字节数、I1–I5）由固定 seed 决定，跨平台逐字节一致（macOS arm64 与 linux/amd64 实测一致）。
- 耗时类读数（编码、gzip、HTTP 回环、收敛 ms）随机器负载漂移：实验 C 的耗时是在 load average ≈ 13 的共享 1 核主机上测的，只作量级参考（复跑一次：全量编码 669.8 ms、gzip 1,928.2 ms）。
- 实验 A 的延迟是虚拟时间，不是真实墙钟，不受机器负载影响。
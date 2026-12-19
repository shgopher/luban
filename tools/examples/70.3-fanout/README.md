# 70.3-fanout：关注关系与扩散

[70.3 关注关系与扩散](../../../v2/L4-组件与技术/70-内容与社交/70.3-关注关系与扩散.md) 的配套代码与真实回显。Go 1.27.1；MySQL 8.4.3、Redis 8.10.2 在远程 Ubuntu 24.04 Docker 容器中实跑（环境记录见 `raw/env.txt`、构建记录见 `raw/build.txt`、清理记录见 `raw/cleanup.txt`）。

## 目录

| 路径 | 作用 | 依赖 |
|---|---|---|
| `code/principle/main.go` | 原理版：5 个粉丝、每页 2 条，快照 + keyset 分页 + 整页重试 + 幂等写入 | 只用 Go 标准库 |
| `code/mysqlbench/main.go` | 20 万行关系、A/B 两种分片键的查询延迟与扫描行数对比 | MySQL 8.4.3 |
| `code/redisbench/main.go` | 逐条 ZADD 与 pipeline 批 100 / 批 1000 的吞吐、10 万 key 内存 | Redis 8.10.2 |
| `code/fanout/main.go` | 100 万粉扩散 demo：限速 5 万行/秒 vs 不限速、幂等、快照反事实 | Redis 8.10.2 |
| `code/production/main.go` | 生产版：MySQL 唯一键 + 软删复活、2501 粉丝扩散、WRONGTYPE 停机续跑、取关软删、裁剪、`-mode=pull` | MySQL 8.4.3 + Redis 8.10.2 |
| `raw/*.txt` | 2026-12-18 远程 Ubuntu Docker 的原始回显 | — |

## 跑法

```bash
cd tools/examples/70.3-fanout/code
go mod download
go run ./principle                 # 原理版，不依赖任何中间件

# 连接参数用环境变量覆盖（默认值：MySQL root:@tcp(127.0.0.1:13390)/，Redis 127.0.0.1:16393）
export LUBAN703_MYSQL_DSN='root:luban703@tcp(127.0.0.1:13390)/'
export LUBAN703_REDIS_ADDR='127.0.0.1:16393'
go run ./mysqlbench
go run ./redisbench
go run ./fanout
go run ./production
go run ./production -mode=pull     # 可退：切拉模式，只写发件箱
```

MySQL 侧需要空库（会自建 `follow_a_*` / `follow_b_*` / `follow` 表）；`mysqlbench` 造 20 万行，跑完可用容器整体删除。容器启动方式见文章生产版「起容器、建表、核心 worker」小节。

## 真实回显与对应正文

| 回显文件 | 内容 | 正文位置 |
|---|---|---|
| `raw/principle.txt` | 3 页手算输出：第 2 页重试 1 次、粉丝 1-5 各 1 条、粉丝 6 为 0 | 原理版 |
| `raw/mysqlbench.txt` | A 路由 2.42 ms / 扫 203 行，A 散射 316.60 ms / 扫 108,058 行，B 反之；加反向索引仍 8 分片 | 实测：分片键选错的代价 |
| `raw/redisbench.txt` | 逐条 3,758 行/秒；批 100 中位 53,195 行/秒；批 1000 中位 58,284 行/秒；95 B/行 | 实测：pipeline 批量 ZADD 的吞吐 |
| `raw/fanout.txt` | 限速 34.295 s / 峰值 35,000 行/秒 vs 不限速 18.519 s / 峰值 84,000 行/秒；ZCARD=1；新关注 500 全排除，反事实 190 漏 / 310 错 | 实测：100 万粉丝的扩散 worker |
| `raw/production.txt` | 1062 / INSERT IGNORE / 复活；WRONGTYPE 停机游标 seq=100 后续跑 25 页 2401 行；总计 2501 行；裁剪 120→100 | 生产版：可验与失败路径 |
| `raw/redis-cli-copy.txt` | ZADD 幂等、ZCARD、ZREVRANGE WITHSCORES、ZREMRANGEBYRANK 返回 0 | 生产版：收件箱命令 |
| `raw/pull-mode.txt` | `mode=pull：跳过 push 扩散…` | 生产版：可退 |
| `raw/env.txt` / `raw/build.txt` / `raw/cleanup.txt` | Ubuntu 24.04.1 LTS、Docker 29.10.2、1 vCPU / 1968 MB；Go 1.27.1 linux/amd64 构建；容器与目录清理确认 | 开头环境说明与清理记录 |

## 会漂的数字

- 实验机是共享 1 vCPU / 2 GB 主机，`mysqlbench` / `fanout` / `redisbench` 的延迟与吞吐受同机其它任务影响会波动（`redisbench` 5 轮 min–max 抖动约 2 倍）；扫描行数（`Handler_read_next`）、`ZCARD`、写入行数、`DBSIZE` 是确定值，判断结论看这些确定值。
- 文中每行 95 B、1.2 亿行 11.4 GB、单连接 34.3 分钟、限速 68.6 分钟 / 16 worker 257.2 秒均标注为「推算」；100 万行 `used_memory` 83.75 MB 是 `raw/fanout.txt` 实测。
- 远程容器 `luban703-mysql`、`luban703-redis`、Docker 网络 `luban703-net` 与 `/root/luban703-20261218` 已在验证后删除；如需重跑，按正文命令重新起容器即可。
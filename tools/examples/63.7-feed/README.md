# 63.7-feed：信息流推 / 拉 / 推拉结合的两层演示

[63.7 信息流（推 / 拉 / 推拉结合）](../../../v2/L4-组件与技术/63-推荐系统/63.7-信息流.md) 的配套示例，分三层：

- `principle/main.go`：不装任何组件，7 个用户（A 3 个粉丝，V 4 个粉丝）跑「全推 / 全拉 / 推拉结合」三种模式，对同一组输入数收件箱写了几行、D 的信息流是不是同一条。
- `bench/main.go`：2000 路发件箱（每路 10 条）做 k 路归并取前 20 条，单次耗时。
- `production/main.go`：真连 Redis 7.4.1，用 ZSET 当收件箱，演示推拉结合、删博 / 取关的读时判定、收件箱裁剪（`ZREMRANGEBYRANK`）、大 V 同步扇出阻塞、Redis 不可用降级读发件箱快照、`-mode=pull` 全量回退。

环境：Apple M1（8 核）/ macOS / Docker 29.9.2 / Go 1.27.1 / Redis 7.4.1（`redis:7.4.1-alpine`）/ `github.com/redis/go-redis/v9` v9.7.0。

## 一、原理版：纯 Go，不用装任何组件

```bash
cd tools/examples/63.7-feed/principle
GO111MODULE=off go run main.go        # 见 raw/principle-2026-12-18.txt
```

输出三行，写收件箱的行数分别是 14 / 0 / 6，D 的信息流三种模式都是 `[202 102 201 101]`——同一份输入、同样的用户可见结果，代价不一样：

```text
push 写收件箱 14 行 | D 的信息流=[202 102 201 101]
pull 写收件箱  0 行 | D 的信息流=[202 102 201 101]
mix  写收件箱  6 行 | D 的信息流=[202 102 201 101]
```

## 二、实测：2000 路归并取前 20 条要多久

```bash
cd tools/examples/63.7-feed/bench
GO111MODULE=off go run main.go        # 见 raw/bench-2026-12-18.txt
```

输出：`2000 路归并取前 20: 单次 20 µs, 单核 50.7k 次/秒`。连跑 4 次在 20–27 µs 之间波动，单核 3.7 万–5.0 万次/秒。

## 三、生产版：真连 Redis 7.4.1

起一个一次性 Redis（`--rm`，停掉容器即删）：

```bash
docker run -d --name luban637-redis --rm -p 16379:6379 redis:7.4.1-alpine

cd tools/examples/63.7-feed/production
go run . -addr 127.0.0.1:16379 -outbox /tmp/outbox.json   # 见 raw/production-2026-12-18.txt
```

全部演示都只碰前缀 `luban637:` 的 key，启动和结束时按前缀清理，不 `FLUSHDB`、不碰同一个库里的其它数据。完整回显见 `raw/production-2026-12-18.txt`，要点：

- 【写】A（3 粉）发 feed:101、feed:102 各扇出 3 行；V（4 粉，达到阈值 4）只写 `outbox:V`，收件箱 +0 行。`ZCARD inbox:B=2 inbox:C=2 inbox:D=2 inbox:E=0 outbox:V=2`。
- 【读】D：`ZREVRANGE inbox:D 0 19` = `[feed:102 feed:101]`，再补拉 V 的 `outbox:V` = `[feed:202 feed:201]`，归并 → `[feed:202 feed:102 feed:201 feed:101]`。
- 【裁】`inbox:trim` 写 1005 条 → `ZREMRANGEBYRANK 0 -1001` 删 5 条 → ZCARD 1005→1000，最老一条 `feed:t0006`。
- 【失败1】大 V 同步扇出 1 000 000 个收件箱（pipeline 1000/批）：2.01–2.28 s（三次）；切拉后只写 1 行：约 0.1 ms；扇出后 DBSIZE=1000013。
- 【失败2】连 `127.0.0.1:16399`：`dial tcp 127.0.0.1:16399: connect: connection refused` → 降级读本地发件箱快照 `outbox.json` → D 的信息流 `[feed:202 feed:102 feed:201 feed:101]`。
- 【判】`SADD deleted feed:101` + `SREM following:D V`（0 次回删）→ 重读 D：`[feed:102]`，`inbox:D` 仍有 2 行。
- 【退】`-mode=pull`：清掉上一轮 key 后重新发布，收件箱写入 0 行，读 D 仍得 `[feed:202 feed:102 feed:201 feed:101]`。

直接用 `redis-cli` 的单条命令与回显见 `raw/redis-cli-2026-12-18.txt`。

## 四、远程 Ubuntu 复验

在远程 Ubuntu（1 核 1 GB，docker 29.x，与别人共用、Load≈20）上用同一批镜像复验过功能：`golang:1.27.1-bookworm` 执行本地交叉编译出的 `linux/amd64` 二进制，`redis:7.4.1-alpine` 起 Redis；功能输出与本地一致。远程负载太高、计时不可用（1 000 000 次扇出 2m24s、2000 路归并 1238 µs），文中所有耗时数字均取本机空闲 Docker 的实测。记录见 `raw/remote-ubuntu-2026-12-18.txt`。验证完成后远程与本地的容器、网络、临时目录均已清理。
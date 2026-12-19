# 70.5-leaderboard：排行榜（热度榜 / 周期榜）

[70.5 排行榜 (热度榜 / 周期榜)](../../../v2/L4-组件与技术/70-内容与社交/70.5-排行榜.md) 的配套代码（Go + Redis 7.4.1）。

```bash
cd tools/examples/70.5-leaderboard/code
go run ./cmd/principle     # 原理版：不需要 Redis，热度分 + 小顶堆 Top-K
go run ./cmd/zsetrank      # 生产版：Redis ZSet，连接 127.0.0.1:16395
go run ./cmd/window        # 周期结算：6 个 10 分钟桶 ZUNIONSTORE 合并成小时榜/滚动窗口
go run ./cmd/rebuild       # 刷榜清洗：剔除异常账号互动后重算重建并切指针
go run ./cmd/hotkey        # 热 key 写对照：单 ZSet vs 16 分片（证明单机 Redis 上分片无增益）
```

Redis 7.4.1 启动方式（任选其一）：

```bash
docker run -d --name luban705-redis -p 127.0.0.1:16395:6379 redis:7.4.1-alpine
# 或者用已有实例，改 cmd/zsetrank/main.go 与 cmd/hotkey/main.go 顶部的 addr
```

`raw/` 是 2026-12-18 在 macOS / Apple 芯片 / Go 1.27.1 / Redis 7.4.1 上的原样输出：

- `raw/principle.txt`：手算对账、同分兜底、10 万条取 Top-100 的堆 vs 全排耗时
- `raw/zsetrank.txt`：同分顺序、10 万条日榜内存与延迟、单 key vs 16 分片读、`ZREVRANK` 名次与未上榜、切指针写错顺序、刷榜冻结、回退
- `raw/window.txt`：6 个 10 分钟桶合并小时榜、滚动窗口滑出/滑入、6 桶 × 1 万成员合并耗时
- `raw/rebuild.txt`：刷榜清洗前后排名变化、重建新 key 并切指针
- `raw/hotkey.txt`：20 万次 `ZINCRBY`、8 并发，单 key 与 16 分片吞吐
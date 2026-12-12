# 41.8-bloom-filter：布隆过滤器原理版 + RedisBloom 生产版

[41.8 布隆过滤器](../../../v2/L4-组件与技术/41-缓存/41.8-布隆过滤器.md) 的示例区：

- `main.go` —— **原理版**：位数组 + 双哈希的最小实现，按 p 反推 m/k，实测误判率，模拟穿透场景。零依赖（只用标准库）。
- `prod-main.go` —— **生产版**：go-redis v9.5.1 调 RedisBloom 的 BF.* 命令，含容量告警（FILTERS > 1）与降级放行。
- `raw-principle.txt` / `raw-production.txt` —— 2026-12-12 本机实测的原始输出。

## 跑法

```bash
# 原理版（无需 Redis）
cd tools/examples/41.8-bloom-filter
go run .

# 生产版：先起 Redis Stack（内含布隆模块；单机版 redis:7.4 没有 BF.* 命令）
docker run -d --rm --name bloom41 -p 6401:6379 redis/redis-stack-server:7.4.0-v3
cd prod && go run .
```

生产版 key 已存在时 `BF.RESERVE` 报 `ERR item exists`、`BF.ADD` 返回 false——重跑第二次的正常现象，换 key 或 `DEL pay:order:bloom` 后即为首跑输出。

## 浮动说明

- 原理版 ①③ 的假阳性是随机撞位，重跑百分数在 ±0.2% 内浮动；② 稳定在 15–16%。
- 生产版 `Size` 字段随 RedisBloom 版本略有出入；`Number of filters`、`WRONGTYPE`、`RENAME` 行为稳定。
- `BF.ADD` 有约 0.1% 的假阳性跳过（返回 0 且不登记），重跑条数会小幅变化，方向不变。

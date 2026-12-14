# 16.6 会话保证：示例区

对应节：[16.6 会话保证：读己之写、单调读、单调写、写跟随读](../../v2/L1-分布式原理/16-一致性模型/16.6-会话保证.md)

## 原理版（纯 Go，不依赖 MySQL / Redis）

```sh
cd principle
go vet main.go && go run main.go
```

- `main.go`：固定 3 副本、每轮 400 次「写 leader → 立刻读」，种子固定为 1–50，取 50 次平均；`random` 随机挑副本、`sticky` 固定读副本 1、`token` 要求副本版本 ≥ 会话令牌。
- `raw.txt`：本机 Go 1.27.1 真实回显；`random` 49.79%/16.07%、`sticky` 75.00%/0.00%、`token` 0.00%/0.00%。
- 会漂的部分：换种子或改每轮次数，百分比会变；正文用的是上面这组种子，别背数字，看相对关系（sticky 单调读 0 但读己之写最差，token 两项都 0）。

## 生产版（MySQL 8.0.46 一主两从 + Redis 7.4.1）

```sh
cd prod
go run main.go   # 需先按正文的建容器 / 配主从命令起好 luban166-* 环境
```

- `main.go`：写走主库；会话令牌存 Redis 的 `session:u1`（string，值是「该会话已见过的最新版本」）；三条读路由 none / sticky / token 的真实对比，含令牌丢失、令牌指向不存在版本两条失败路径，以及等待超时回主库的可退。
- `go.mod` / `go.sum`：钉死 `go-sql-driver/mysql v1.9.3` 与 `go-redis/redis/v9 v9.7.3`，本机 Go 1.27.1 实测。
- `raw-prod.txt`：本机 Docker 29.9.2 / MySQL 8.0.46 / Redis 7.4.1-alpine 真实回显（P0–P9）。
- 环境只创建 `luban166-m/r1/r2/redis` 与 `luban166-net`，未删除任何既有容器、镜像、卷或数据；重跑会把主库复位到 `version=1`。

## 数字对账

| 正文说法 | 证据 |
|---|---|
| 随机路由读己之写违例 49.79%、单调读违例 16.07% | `raw.txt` random 行 |
| 粘性路由单调读 0、读己之写 75% | `raw.txt` sticky 行 |
| 令牌路由两项都 0 | `raw.txt` token 行 |
| 写完读旧副本拿到 version=1、读主库 version=2 | `raw-prod.txt` P3 |
| 粘性路由两次读都是 version=1 | `raw-prod.txt` P4 |
| 跨副本读版本 2→1 倒退 | `raw-prod.txt` P5 |
| 令牌等待超时回主库拿到 version=2 | `raw-prod.txt` P6 |
| 令牌丢失退回无保证、令牌 99 永远等不到 | `raw-prod.txt` P7 / P8 |

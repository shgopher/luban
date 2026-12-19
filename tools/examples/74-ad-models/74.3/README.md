# 74.3 竞价与计费

[74.3 竞价与计费](../../../v2/L4-组件与技术/74-广告与营销架构/74.3-竞价与计费.md) 的配套代码：Go 原理版、预算平滑与无效点击小算例，外加一个真实 Redis 的生产版演示。

## 目录

| 路径 | 对应内容 | 跑法 |
|---|---|---|
| `main.go` | 原理版：四种出价折算 eCPM、排序、一价/二价折算 | `go run main.go` |
| `pacing/main.go` | 预算平滑：尽快 vs 按流量比例 | `go run ./pacing/main.go` |
| `clicks/main.go` | 无效点击过滤对 CPC 收入的影响 | `go run ./clicks/main.go` |
| `prod/` | 生产版：Redis 8.10.2 + Lua 原子扣减预算、`click_id` 幂等 | 见下 |

## 生产版：Docker 里的 Redis 8.10.2

固定镜像 digest：`redis@sha256:97ec88159e6d7cfb5ddef9015386087d58a912de80112f06ebdfa78fa5989901`（Redis 8.10.2）、`golang@sha256:8d48e12ec56735e9358640898b9d9b9fcca110612ed8a5567438c0a1baa24e66`（Go 1.27.1），Go 依赖 `github.com/redis/go-redis/v9 v9.17.3`。

```bash
docker network create luban743-net
docker run -d --rm --name luban743-redis --network luban743-net \
  -p 127.0.0.1:56379:6379 \
  redis@sha256:97ec88159e6d7cfb5ddef9015386087d58a912de80112f06ebdfa78fa5989901
docker exec luban743-redis redis-server --version

cd prod
docker run --rm --network luban743-net \
  -e REDIS_ADDR=luban743-redis:6379 \
  -v "$PWD":/src -w /src \
  golang@sha256:8d48e12ec56735e9358640898b9d9b9fcca110612ed8a5567438c0a1baa24e66 \
  sh -c "go run ."

# dry-run：只判定不扣款
docker run --rm --network luban743-net \
  -e REDIS_ADDR=luban743-redis:6379 -e DRY_RUN=1 \
  -v "$PWD":/src -w /src \
  golang@sha256:8d48e12ec56735e9358640898b9d9b9fcca110612ed8a5567438c0a1baa24e66 \
  sh -c "go run ."

# 收工
docker rm -f luban743-redis
docker network rm luban743-net
```

`prod/deduct.lua` 是 Redis 端执行的原子脚本（幂等检查 + 余额检查 + `DECRBY` + `SADD`），返回码：`1` 成功、`0` 预算不足、`2` 重复、`3` dry-run 可扣、`4` dry-run 会拒绝。

## 真实回显

完整原始输出在 [../raw-74.3.txt](../raw-74.3.txt)：

- 原理版：D oCPX 以 eCPM 50.40 元排第一；一价 45.00 元/次转化，二价 26.79 元/次转化。
- 预算平滑：尽快第 15 小时耗尽（6h 3195 / 12h 8243）；按流量比例第 24 小时耗尽（6h 1597 / 12h 4121）。
- 无效点击：5% / 10% / 20% 时计费点击 5700 / 5400 / 4800，收入 3420 / 3240 / 2880 元。
- 生产版：非原子并发 50 笔全部放行、余额 -5000 分；无幂等时同一 `click_id` 扣两次；Lua 版并发 50 个不同事件成功 33 笔、预算不足 17 笔、余额 100 分，重复事件返回 2 不重复扣费；`DRY_RUN=1` 余额保持 10000 分；Redis 不可达时启动失败 exit 1。

## 会漂的数

- 非原子失败路径输出“放行 50 笔、余额 -5000 分”依赖代码中 10 毫秒的模拟耗时让 50 个 goroutine 都先读到 10000 分；去掉这个 sleep 或机器极慢时可能只有部分请求超卖，但余额为负的结论不变。
- dry-run / Redis 不可达里的报错日志带时间戳，以及 go-redis 重试次数日志的行数可能随版本/时序略有差异，关键行是返回码与 `redis 不可用，拒绝启动`。
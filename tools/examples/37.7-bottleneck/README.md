# 37.7-bottleneck：扩容没效果时，怎么把瓶颈层找出来

[37.7 扩展瓶颈识别](../../../v2/L3-质量属性/37-扩展性/37.7-扩展瓶颈识别.md) 的配套程序。原理版是纯算术，生产版是真实 `net/http` 服务 + 真实 HTTP 客户端，两层用同一组服务时间（DB 5ms），但生产版换了注入速率，正文已注明。

```bash
cd tools/examples/37.7-bottleneck
go run ./principle/mini      # 正文摘录：三层容量与利用率
go run ./principle           # 完整算术：阿姆达尔、端口/连接上限、M/M/1、USE
go run ./principle/full      # 含 Erlang-C 的 P99 估算，复核 100→63ms
go run ./production          # 默认 DB 并发 8、注入 2500 QPS、持续 3 秒
DB_SLOTS=16 go run ./production
go vet ./...
```

环境：go1.27.1 darwin/arm64，Apple M1，macOS 15.6。生产版监听 `127.0.0.1:0` 由内核分配端口，跑完自己关闭，不留后台进程。

## 真实输出

分三份归档在 `raw/`：

- `raw/principle.txt`：最小版与完整算术版，端口 28,232 个、TIME_WAIT 60s 折算约 470（四舍五入打印 471）连接/秒、`64KB/40ms=1.6MB/s=12.8Mbps`、`14.88 Mpps`、池 20/50ms=400 QPS、M/M/1 的 1/4/9/19 倍。
- `raw/principle-full.txt`：`service 4→32` 吞吐 1473→1520 QPS（+3.2%）、db ρ 92.1%→95.0%、端到端 P99 100→63ms；`db 8→16` 吞吐 3040 QPS（+100%）。
- `raw/production.txt`：DB 并发 8 时成功约 1500 QPS、错误率约 38%；DB 并发 16 时成功约 2470 QPS、错误率 0%。端口每次不同，QPS 会漂几十，看量级不看个位。
- `raw/failures.txt`：DB 并发 1 → 错误率 92%；`STRICT_LIMIT=0` 降级返回 200 且带 `X-Degraded`，不再发 429；`DB_SLOTS=abc` → `invalid DB_SLOTS: strconv.Atoi: parsing "abc": invalid syntax`，退出码 1。

## 三组数为什么会漂

1. 生产版的 QPS 是本机真实计时，调度抖动会让成功数差几十；正文写的是归档那一次的原值。
2. 生产版只统计**成功请求**的 p99，被 429 拒绝的请求不进延迟样本——这正是「只看 P99 会漏掉打满」的现场证据，错误率才是 USE 里的 E。
3. `raw/principle.txt` 里的 `470/471` 是同一个数：`28232÷60=470.5`，程序用 `%.0f` 打印成 471，正文按量级写「约 470」。

## 改参数玩法

把 `DB_SLOTS` 改成 32、`RATE_QPS` 改成 5000，错误率会重新冒出来，瓶颈换到网关或压测客户端；把 `STRICT_LIMIT=0`，429 变成带 `X-Degraded` 的 200，用来在过载时先保可用再查根因。改完同步正文的数字。

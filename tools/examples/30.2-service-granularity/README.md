# 30.2 服务粒度：同一组数字的两层演示

对应节：[30.2 服务粒度](../../../v2/L2-架构风格/30-微服务/30.2-服务粒度.md)。

- **原理版**：只算 `p^n`、`s × t` 与 `50 + (k−1)×1`，固定输入 `p=0.999`、单跳 1ms、纯计算 50ms、每月 43200 分钟。输出是确定值，本机与远程逐字一致。
- **生产版**：真 `net/http` 服务（8 个监听在 `127.0.0.1` 随机端口）+ 真 HTTP 调用 + 真 `500` 与真客户端超时。用**另一组数据**：每跳固定处理 20ms，因为这里要看的是真实调用形状，不是复现 1ms 的假设。
- 两层约定同一个口径：`n` = 关键路径上必须成功的服务数，`s` = 串行跳数。原理版 `D` 与生产版 `-mode fanout` 都是 8 服务、3 跳。

## 跑法

```bash
cd tools/examples/30.2-service-granularity
go vet ./...
go run ./principle                                    # 确定性算术
go run ./production -mode serial                       # n=8 s=8，健康
go run ./production -mode fanout                       # n=8 s=3，健康
go run ./production -mode merge                        # n=5 s=2，健康
go run ./production -mode fanout -fail-service 4       # 失败路径一：真 HTTP 500
go run ./production -mode fanout -fail-service 4 -optional 4  # 可退：把 svc4 改成可失败
go run ./production -mode fanout -slow-service 5 -timeout-ms 100  # 失败路径二：真超时
```

回显：`raw/principle-raw.txt`、`raw/production-baseline-local.txt`、`raw/production-local-raw.txt`。

## 远程怎么跑

服务器 `root@189.24.91.75`（Linux 6.8.0-48，Go 1.24.5）。只在 `/tmp/luban302-20261213/` **新建**目录解包源码并跑 `go vet ./...`、上面全部命令；没有删除、停止或修改服务器上的任何既有对象。回显在 `raw/production-remote-raw.txt`：原理版与本机逐字一致；生产版 `elapsed_ms` 因机器负载略有浮动（本机 176/64/42ms，远程约 8×/3×/2× 的跳数形状一致）。

## 浮动说明与边界

- `elapsed_ms` 是实测墙上时间，会漂；判据看 `status / n / s / hard_failed`，不看毫秒的绝对值。
- `50ms / 1ms / p=0.999 / 0.8 与 0.625 折算系数`是假设与经验口径，不是实测性能；改输入要连结论一起改。
- `optional` 只是演示「把必须成功改成可失败」这一个动作；真实系统里还要写清失败时返回什么（缓存 / 默认值 / 拒绝），见 35.6 熔断与降级。
- 生产版只在本机回环起 8 个进程，没有引入注册中心、网关、数据库；它演示的是**调用形状**，不是一套可直接上线的订单系统。

# 33.6 BFF 与 API 组合

对应正文：[33.6 BFF 与 API 组合](../../v2/L2-架构风格/33-部署形态/33.6-BFF与API组合.md)。

两层演示：

- **原理版**（本目录 `main.go`）：6 服务 × 4 客户端的 N×M 账，`go run .` 直接跑。
- **生产版**（`production/main.go`）：两个真实 HTTP 下游 + 一个 BFF，各监听本机端口；演示聚合、字段裁剪、并行调用、超时/500 两条降级路径与 `DIRECT=1` 可退开关。

## 跑法

```bash
cd tools/examples/33.6-bff
go run .                       # 原理版：N×M 算账
cd production && go run .      # 生产版：正常/超时/500 三条路径
DIRECT=1 go run .              # 可退：关掉 BFF，返回 503
```

前置：Go 1.27（本机 `go version` 为 go1.27.1 darwin/arm64）。无第三方依赖。生产版占用本机 18080/18081/18082 三个端口，跑完进程随 `go run` 结束释放；如端口被占，改 `main.go` 顶部三个常量。

## 真实输出

原理版（本机实测，逐字同 `raw.txt`）：

```
=== 直连 N 个服务 vs 一个 BFF（移动端视角）===
指标                                 直连             BFF            变化
首屏请求数                              6              1              -83%
下行字节/次（移动端）                        48.0 KB        14.4 KB        -70%
串行首屏延迟（RTT 200ms）                  1200 ms        230 ms         -81%
客户端侧集成点                            24             4              -83%
服务改字段要发版的端数                        4              0              -100%

BFF 侧要维护的适配点 = 4 个 BFF × 6 个服务 = 24 个（集中在服务端，可复用、可灰度）
直连时这些适配逻辑分散在 4 个客户端里，且要跟随客户端发版（iOS 审核 1–3 天）
```

生产版（本机实测，逐字同 `production/raw.txt`）：

```
[正常] 200 {"degraded":false,"id":"SKU-1","name":"保温杯","price":12900,"review":"保温效果不错"}
  [BFF] 评价调用失败: Get "http://127.0.0.1:18082/review?slow=1": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
[评价超时] 200 {"degraded":true,"id":"SKU-1","name":"保温杯","price":12900,"review":""}
  [BFF] 商品调用失败: status 500
[商品 500] 200 {"degraded":true,"id":"SKU-1","name":"保温杯（兜底）","price":0,"review":"保温效果不错"}
```

`DIRECT=1` 可退（本机实测）：

```
[正常] 503 BFF disabled, call services directly
[评价超时] 503 BFF disabled, call services directly
[商品 500] 503 BFF disabled, call services directly
```

## 假设与浮动说明

- 原理版的 6/4/8KB/30%/200ms/30ms 是**示例假设**，不是实测生产数据：换一组输入，百分比立刻变；正文用它是为了把「N×M 收敛」的算式走一遍。产物字节数与耗时随业务变化，看形状不看末位。
- 生产版的两个下游是本进程内起的真实 HTTP 服务，不是压测；`degraded` 字段的出现顺序由 JSON map 编码决定（Go 按 key 排序），与代码里 map 字面量的书写顺序无关。
- 评价超时那行外层用 1s 超时、BFF 内部下游用 200ms 超时；若两者都设 200ms，会出现级联超时，调用方在 BFF 降级返回前就超时——这正是正文提到的坑。

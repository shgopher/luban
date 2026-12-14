# 28.2 ESB 示例区

对应节：[28.2 ESB](../../../v2/L2-架构风格/28-面向服务与集成/28.2-ESB.md)。

这里给两层演示：原理版用纯 Go 标准库复现「路由 → 映射 → 毒消息进死信」；生产版用 Redis 7.4.1 的 Streams + go-redis v9.7.0，把规则留在可测试的 Go 代码里。

## 跑法

```bash
cd tools/examples/28.2-esb

# 原理版：不需要任何外部组件
go run ./cmd/principle

# 转换开销：同一批 2 万条报文，5 轮取中位
go run ./cmd/bench

# 生产版：需要 Redis；DB 3 用来隔离实验数据
cd cmd/production
go run . -addr 127.0.0.1:56394 -db 3
go run . -addr 127.0.0.1:56394 -db 3 -replay      # 死信修好后重投
go run . -addr 127.0.0.1:56394 -db 3 -no-seed     # 只消费重投的消息
go run . -addr 127.0.0.1:56394 -db 3 -dry         # 只读不确认
go run . -addr 127.0.0.1:1 -db 3                  # 连接失败路径，退出码 2
```

前置：本地 Go 1.27.1（远程 Linux 1.24.5 亦可）；生产版需要可达的 Redis 7.4.1。远程实验用的是 `root@189.24.91.75` 上已有容器 `luban294-redis`（宿主端口 56394），只向 DB 3 写了 `luban282:*` 前缀的 key，未创建、修改或删除任何既有对象。

## 真实输出

- `raw/principle-local.txt`：本机 M1 / Go 1.27.1；远程 1 vCPU Linux 6.8 / Go 1.24.5 逐字一致（见 `raw/linux-raw.txt` 首段）。
- `raw/bench-local.txt`：本机 5 轮，中位 93.6×（min 60.9 / max 100.5），checksum 两路径均为 20418990000。
- `raw/linux-raw.txt`：远程完整回显，含 bench 中位 370.7×（min 307.8 / max 410.7）、生产版首跑 / 重放 / dry / 错误地址四段。

## 浮动说明

- 倍数会随 CPU、Go 版本与机器负载大幅变化：同一份源码本机 93.6×、远程 1 核 370.7×。正文只取「量级差两个数量级」这个结论，不把倍数当常数。
- 消息 ID（`1797146452xxx-0`）由 Redis 服务器时间戳生成，重跑必然不同；正文引用时保留原样，读者重跑对形状不对数字即可。
- `-dry` 不确认消息，同一批消息会留在消费组的 pending 列表里；再次读取需要用 `XAUTOCLAIM` 或换个消费组，示例没有替读者做这个决定。

## 边界

- 原理版与生产版的 `mapOrder` 逐字相同，故意让两层用同一组输入对拍。
- 生产版只演示「总线搬消息、规则在代码里」这一条现代替代路径；它不是 Apache Camel / BPEL 的等价实现，正文对此有明确说明。

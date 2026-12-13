# 31.4 事件 Schema 演进 — 可复跑示例

对应节：[31.4 事件 Schema 演进](../../../v2/L2-架构风格/31-事件驱动/31.4-事件Schema演进.md)

本目录回答三件事：九种改动在两个方向上分别会怎样、消费端宽松/严格解析的差别、CI 与历史数据两道检查怎么真跑。

## 跑法

前置：Go 1.24+、jq 1.7+、可选 buf 1.50.1（只在跑 proto 检查时需要）。

```bash
cd tools/examples/31.4-schema-evolution
go run principle/main.go          # 原理版：九种改动的兼容判定
go run consumer/main.go           # 生产版：宽松解析 vs 严格解析
bash history/scan.sh              # 生产版：扫描历史事件里已删除的枚举值（有残留时退出码 1）

# proto 结构检查：需要 buf；本目录故意放了两份新定义
cd proto/safe && buf breaking --against ../old      # 加可选字段：退出码 0
cd ../new && buf breaking --against ../old          # 删字段 + 改类型：退出码 100
```

`raw.txt` 是在远程 Ubuntu 24.04.1 / Linux 6.8.0-48-generic / Go 1.24.5 / jq 1.7.1 / buf 1.50.1 上跑出来的完整回显；本机 Go 1.27.1 的 `go run` 两份程序输出与之逐字一致。

## 真实输出（关键几行）

```text
加可选字段            B=OK  (全部字段可理解) F=OK  (全部字段可理解)
加必填字段            B=失败  (缺必填字段 coupon) F=OK  (全部字段可理解)
删必填字段            B=OK  (全部字段可理解) F=失败  (缺必填字段 promo)
加枚举值             B=OK  (全部字段可理解) F=降级  (status 未知枚举 partial_refund 走 default)
删枚举值             B=降级  (status 未知枚举 partial_refund 走 default) F=OK  (全部字段可理解)
严格解析·加必填字段：B=失败 F=失败
```

```text
降级：未知状态 "partial_refund"，记录告警并跳过
未知字段 coupon 被忽略，order_id=o-1
严格解析错误：json: unknown field "coupon"
```

```text
发现已删除但仍可能出现在历史事件里的枚举值：
partial_refund
```

```text
order.proto:5:1:Previously present field "3" with name "status" on message "OrderPlaced" was deleted.
order.proto:7:3:Field "2" with name "amount" on message "OrderPlaced" changed type from "int32" to "string".
breaking_buf_exit_100
safe_buf_exit_0
```

## 浮动说明

- `buf breaking` 的退出码 100 表示该命令判出破坏性变更，不是程序崩溃；加可选字段时为 0。
- `scan.sh` 发现残留枚举值时退出码为 1，这是故意的：CI 要据此拦住发布。
- 数值 `3000000000` 固定在 int32 范围外；换掉它，加宽那一行会变成双向 OK。
- `seen.txt` / `allowed.txt` / `gone.txt` 是 `scan.sh` 的运行产物，rerun 会覆盖，不参与判定口径。

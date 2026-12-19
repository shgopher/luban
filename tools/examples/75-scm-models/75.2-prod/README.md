# 75.2 生产版：Redis 8.10.2 ATP 原子预占

对应 [75.2 履约与订单路由](../../../v2/L4-组件与技术/75-供应链与物流架构/75.2-履约与订单路由.md)。

- 运行环境（已实测）：远程 Ubuntu Docker；`redis:8.10.2` 容器（`127.0.0.1:16379`）；Go 客户端 `github.com/redis/go-redis/v9 v9.7.3`；程序在 `golang:1.27.1-bookworm` 容器内编译运行。
- 复现步骤：

```bash
docker run -d --rm --name luban752-redis -p 127.0.0.1:16379:6379 redis:8.10.2
cd tools/examples/75-scm-models/75.2-prod
REDIS_ADDR=127.0.0.1:16379 go run .
# 只读检查（dry-run），不写 Redis：
REDIS_ADDR=127.0.0.1:16379 go run . -dry-run
```

- 真实回显：`../raw-75.2-prod.txt`（正常路径、三条失败路径、可退与 dry-run）。
- 输入与原理版一致：现存量 100、预占 30、安全库存 0 → ATP = 70；每单 3 件 → 应放行 23 单、余 1 件。
- key 设计：`stock:75.2:atp:SKU-Z`（字符串，当前 ATP）、`stock:75.2:res:SKU-Z`（哈希，订单号 → 件数）、`stock:75.2:exp:SKU-Z`（有序集合，到期毫秒时间戳 → 订单号）。
- 四个 Lua 脚本：`reserveScript`（读-判-扣-记预占，一次 `EVAL` 原子执行，重复订单号返回 2）、`releaseScript`（取消释放，幂等）、`commitScript`（支付转实扣，不回补 ATP）、`expireScript`（按到期有序集合回收过期预占回补 ATP）。
- 浮动说明：并发场景用屏障固定了“200 个请求都读到 70 再扣”的最坏时序，数字稳定；`[4]` 的 1.2 秒等待依赖 TTL=1s，机器极慢时仍应到期；其余输出为确定性结果。
# 74.2 生产版：Redis 8.10.2 位图人群集合运算

对应 [74.2 定向与人群](../../../v2/L4-组件与技术/74-广告与营销架构/74.2-定向与人群.md)。

- 运行环境（已实测）：远程 Ubuntu Docker；`redis:8.10.2` 容器；Go 客户端 `github.com/redis/go-redis/v9 v9.7.3`。
- 复现步骤：

```bash
docker run -d --rm --name luban74-redis -p 127.0.0.1:16379:6379 redis:8.10.2
cd tools/examples/74-ad-models/74.2-prod
REDIS_ADDR=127.0.0.1:16379 go run .
```

- 真实回显：`../raw-74.2-prod.txt`（正常路径）与 `../raw-74.2-prod-failures.txt`（位图长度不一致少 4 人、源 key 缺失静默变数、`maxmemory` OOM、COPY/RENAME 回滚）。
- 说明：位图按设备下标写 `SETBIT`；`BITOP AND/OR/XOR` 做集合运算；`BITCOUNT` 数人数；`EXISTS` 校验源包；`EXPIRE` 设 30 天 TTL。`-skip-seed` 只做运算不重写源包。
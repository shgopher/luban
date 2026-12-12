# 41.12-compact-encoding：紧凑编码的字节账（原理版）+ 真 Redis 上的编码与连锁（生产版）

[41.12 紧凑编码的演进](../../../v2/L4-组件与技术/41-缓存/41.12-紧凑编码的演进.md) 的示例区。

- `sim/main.go` —— **原理版**：按 ziplist.c / listpack.c 的规则自己算字节，给出「每项多少字节」和「头部插入引发多少项改写」。零依赖，不连 Redis。
- `prod/main.go` —— **生产版**：只用标准库手写 RESP 客户端，对着真 Redis 打 `OBJECT ENCODING` / `MEMORY USAGE` / `DEBUG OBJECT`，并量「连锁更新」的真实耗时。三个子命令：
  - `encodings`：Redis 8.x 上各结构的编码与服务端内存账
  - `degrade`：一个字段多 1 字节让整个 hash 退化；删回去不会自己变回来；重建才恢复
  - `cascade`：Redis 3.0.x（列表 = 一整块 ziplist）上量 `LPUSH` 的 0.7 ms vs 1257 ms
- `raw-principle.txt` / `raw-encodings.txt` / `raw-degrade.txt` / `raw-cascade.txt` —— 2026-12-12 本机实测原始输出，逐个对应上面的命令。

## 跑法

```bash
# 原理版（不要 Redis）
cd tools/examples/41.12-compact-encoding/sim
go run .

# 生产版 A：编码与内存账（Redis 8.10.2）
docker run -d --rm --name r41 -p 6379:6379 redis:8.10.2
cd ../prod
REDIS_ADDR=127.0.0.1:6379 go run . encodings
REDIS_ADDR=127.0.0.1:6379 go run . degrade

# 生产版 B：连锁更新（Redis 3.0.7；列表还是一整块 ziplist 的最后一版时代）
docker run -d --rm --name r30 -p 6397:6379 redis:3.0.7-alpine \
  redis-server --list-max-ziplist-entries 20000 --list-max-ziplist-value 1000 --save ''
REDIS_ADDR=127.0.0.1:6397 go run . cascade
```

`cascade` 要在 Redis 3.0.x 上跑：3.0 之后列表改成了 quicklist（链表 + 每节车厢一块紧凑块，单节车厢最多 8 KB），
连锁被关进一个车厢里，量不出「一项带全表」的效果。这不是版本偏好，是这个实验必须在「列表 = 一整块」的
实现上才成立。

## 浮动说明

- `cascade` 的绝对耗时随机器波动（本机 M 系列 0.6–0.8 ms / 1210–1355 ms），倍数稳定在 1000 倍以上；两轮之间差几倍属正常，方向不变。
- `MEMORY USAGE` 含 key 头与分配器取整，同一份数据重跑会差几十字节到几百字节；`每项` 列的取整也会跟着跳 1。
- `hash 513 字段` 的内存随哈希表扩容时机略有出入（本机两次分别 54331 / 58432 字节，因为第二次多了一个 65 字节字段）。
- Redis 8 与 7 的默认阈值一致（`hash-max-listpack-entries 512`、`hash-max-listpack-value 64`、`list-max-listpack-size -2`、`set-max-listpack-entries 128`、`zset-max-listpack-entries 128`），但列表在 8.x 里小对象直接是 `listpack`，7.0 时代返回的是 `quicklist`。

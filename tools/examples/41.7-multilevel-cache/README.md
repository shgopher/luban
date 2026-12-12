# 41.7 多级缓存：原理仿真 + 三层生产演示

对应节：[41.7 多级缓存](../../../v2/L4-组件与技术/41-缓存/41.7-多级缓存.md)

- `sim/`：原理版。逻辑时钟仿真「写入 v2 之后五个缓存位置各自旧多久」，`go run .` 瞬间跑完 601 秒。
- `prod/`：生产版。ristretto(L1) + Redis 8(L2) + Nginx `proxy_cache`(L3)，三个场景全部实测。

## 前置

| 组件 | 版本 | 地址 | 怎么起 |
|---|---|---|---|
| Go | 1.27.1 | — | 本机 |
| Redis | 8.10.2 | `127.0.0.1:6394` | `redis-server --port 6394 --daemonize yes --save '' --appendonly no` |
| Nginx | 1.27.5（`nginx:1.27-alpine`） | 宿主 `localhost:8091` | 见 `nginx/nginx.conf` 与 `prod/nginx-demo.sh` |

## 跑法

```bash
cd sim && go run .                                  # 原理仿真
cd prod && go run . -scenario=stampede              # 回源放大：singleflight 100 -> 1
cd prod && go run . -scenario=fallback              # L2 挂掉的降级路径
cd prod && ./nginx-demo.sh                          # L3 三层全链路（自动起 Redis/应用/Nginx 并清理）
```

## 真实输出

原始输出留存在本目录：`raw-sim.txt` / `raw-stampede.txt` / `raw-fallback.txt` / `raw-nginx.txt`。
（本机 macOS + Apple M1，Go 1.27.1，Redis 8.10.2，nginx 1.27.5；耗时数字会随机器漂移，回源次数不会。）

### sim（原理仿真）

```
t=0 写入 v2：删 L2、广播删 L1（10 个实例只收到 8 个）、purge CDN（边缘B 失败）
  t=1s    L1 旧值 2/10 实例   CDN 旧值 1/2 边缘   DB 回源 8 次   L2 命中 0 次
  t=6s    L1 旧值 0/10 实例   CDN 旧值 1/2 边缘   DB 回源 0 次   L2 命中 10 次
  t=601s  L1 旧值 0/10 实例   CDN 旧值 0/2 边缘   DB 回源 0 次   L2 命中 10 次
```

### stampede（回源放大与 singleflight）

```
L1/L2 全空，100 个并发请求同一个 key：
  无 singleflight：DB 被查了 100 次（每个请求各查各的）
  有 singleflight：DB 被查了 1 次（100 个请求共享同一次回源）
```

### fallback（L2 挂掉的降级路径）

```
L2 正常：hit=L2 cost=224.375µs val={"id":42,"price":8900}
L2 挂掉后：hit=DB cost=830.695833ms val={"id":42,"price":9900}（总耗时 830.695917ms，业务仍返回 200）
  本次回源总数 dbLoads=2 —— 降级路径：跳过 L2 直接读 DB，牺牲延迟换可用
```

`dbLoads=2` 的构成：预热那一次（L2 冷，回源 DB）+ 挂掉后那一次。挂掉后的 0.8 秒不是 DB 慢——
是 go-redis 对已死的 L2 反复重试拨号，这正是「L2 故障要配短超时与熔断」的实测依据。

### nginx-demo（L3 全链路）

```
① 冷启动：X-Cache-Status: MISS -> HIT；HIT 那次应用日志没有新行（L3 命中不经过应用进程）
② 写新值 9900、删 L2 后：直连应用返回 9900，但经 Nginx 仍返回 8900（X-Cache-Status: HIT）
③ 10 秒 TTL 过期：X-Cache-Status: EXPIRED，返回 9900
```

应用进程逐请求日志（来自 serve.log）：

```
req 14:35:09.008 hit=DB dbLoads=1 cost=30.206833ms   ← 第一次 MISS 回源
req 14:35:09.109 hit=DB dbLoads=2 cost=21.786958ms   ← ② 里直连应用的那次（L2 已删）
req 14:35:20.181 hit=L2 dbLoads=2 cost=694.667µs     ← ③ TTL 过期后回源，回填了 L2
```

注意 ① 的第二次 HIT 与 ② 的第三次 HIT 都没有产生日志行——L3 命中时源站进程完全不被打扰，
这就是「外层买延迟」和「漏一个洞源站救不了」的同时成立。

## 已知边界

- 演示用单实例 L1，省略了跨实例失效广播；多实例的广播与 TTL 兜底见正文「失效传播」。
- DB 是带 20ms 延迟的内存表，只为量化回源代价；接真库时把 `dbGet` 换成 SQL 即可。
- Nginx 开源版没有内置 purge 接口，失效只能靠 TTL 或删缓存文件——这正是正文「CDN purge 当异步、可能失败」的生产版对应物。

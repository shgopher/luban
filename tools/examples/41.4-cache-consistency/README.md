# 41.4 原理版：五种写法的脏缓存

对应节：[41.4 缓存一致性策略](../../../v2/L4-组件与技术/41-缓存/41.4-缓存一致性策略.md)

两个 `map` 分别扮演数据库和缓存，不装 Redis、不装 MySQL，`go run .` 直接跑。
每步打印 `+Nms`，正文里的手算表就是照这条时间轴写的。

```bash
$ go run .
=== 同一组并发时序，五种写法（+Nms 是相对写请求开始的时间）===

  +0    写: 删缓存                     DEL product:42
  +5    读: miss                    去库里查
  +5    读: 读到                      db price=89 ver=2
  +16   读: 回填                      cache price=89 ver=2
  +20   写: 写库完成                    db price=79 ver=3
① 先删缓存 → 写库
  → db price=79 ver=3 | cache price=89 ver=2 | ✗ 脏：缓存停在旧版本，直到 TTL 或下一次写

  +5    读: miss                    去库里查
  +5    读: 读到                      db price=89 ver=2
  +8    写: 写库完成                    db price=79 ver=3
  +8    写: 删缓存                     DEL product:42
  +16   读: 回填                      cache price=89 ver=2
② 先写库 → 删缓存
  → db price=79 ver=3 | cache price=89 ver=2 | ✗ 脏：缓存停在旧版本，直到 TTL 或下一次写

  +2    写: 写库完成                    db price=79 ver=3
  +2    写: 第一次删                    DEL product:42
  +6    读: miss                    去库里查
  +6    读: 读到                      db price=79 ver=3
  +17   读: 回填                      cache price=79 ver=3
  +43   写: 第二次删                    DEL product:42（兜住晚到的回填）
③ 写库 → 删 → 延迟再删(T=40ms)
  → db price=79 ver=3 | cache <空>（下次读会回源） | ✓ 一致：下次读不会读到旧值

  +2    写A: 写库                     db price=79 ver=3
  +5    读: miss                    去库里查
  +5    读: 读到                      db price=79 ver=3
  +10   写B: 写库                     db price=69 ver=4
  +10   写B: 更新缓存                   cache price=69 ver=4
  +16   读: 回填                      cache price=79 ver=3
  +33   写A: 更新缓存                   cache price=79 ver=3
④ 写库 → 更新缓存（双写）
  → db price=69 ver=4 | cache price=79 ver=3 | ✗ 脏：缓存停在旧版本，直到 TTL 或下一次写

  +5    慢读: 读到                     db price=89 ver=2（旧值）
  +8    写: 写库完成                    db price=79 ver=3
  +8    写: 删缓存                     DEL product:42
  +12   快读: 读到                     db price=79 ver=3（新值）
  +14   快读: 回填                     cache price=79 ver=3
  +31   慢读: 放弃回填                   缓存里已有 ver=3，比我的 ver=2 新
⑤ 版本号 CAS 回填
  → db price=79 ver=3 | cache price=79 ver=3 | ✓ 一致
```

## 哪些数会漂

`+Nms` 是真实耗时，跟着机器负载在 ±5ms 内浮动；**结论（脏 / 一致）不漂**，
因为每一段都用固定的 `sleep` 把先后关系钉死了：读请求一定在写库过程中读到旧值，
回填一定晚于删除。换成慢机器，时间变长，顺序不变。

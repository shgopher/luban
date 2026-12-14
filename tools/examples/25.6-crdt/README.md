# 25.6-crdt：计数 / 集合 / 寄存器的可合并演示

[25.6 CRDT](../../../v2/L1-分布式原理/25-并发、冲突与幂等/25.6-CRDT.md) 的配套代码。两层都能独立跑：原理版只用 Go 标准库，生产版用真实 Redis 7.4.1 + `go-redis` v9.24.1。

## 原理版（它怎么动）

```bash
cd tools/examples/25.6-crdt/principle
go run .          # Go 1.27.1 本机；Go 1.24.5 Linux 同样可跑
go vet ./...
```

`main.go` 里 `GCounter.merge` 逐副本取 max，`ORSet.merge` 逐元素合并 tag 集合。真实输出见 [`raw/local-principle.txt`](raw/local-principle.txt)，远程 Linux 输出见 [`raw/remote-principle.txt`](raw/remote-principle.txt)，两端逐字一致。关键读数：

```text
merge [0 1 2] -> [R0=1 R1=10 R2=2] 合计=13
... 全 6 种顺序都是 13
结果集合：1 种不同值，[13]
合并 C 两次： [R0=1 R1=10 R2=2] 合计= 13
④ OR-Set A = [x(a1) y(a2)]  B = [x(b1)]
   A∪B = [x(a1,b1) y(a2)]
   B∪A = [x(a1,b1) y(a2)]
   (A∪B)∪B = [x(a1,b1) y(a2)] （与 A∪B 相同 = true )
⑤ LWW-Register 最终 = 稿B (时间戳 = 1020 )
   MV-Register 并发保留 = [稿A 稿B]
```

tag 名、`稿A/稿B` 等是固定字面量，不随环境漂；输出里集合按字典序打印，避免 map 随机序。

## 生产版（它怎么上线）

版本钉死：`redis:7.4.1-alpine`（Docker 镜像 ID `c1e88455c852`）、`github.com/redis/go-redis/v9 v9.24.1`、`go 1.24`。Go 客户端用 `logging.Disable()` 关掉带时间戳的连接池日志，否则两端回显无法逐字对拍。

```bash
cd tools/examples/25.6-crdt/production
go build -o /tmp/luban256-prod .
docker run -d --name luban256-redis -p 56386:6379 redis:7.4.1-alpine
bash run.sh
```

可抄脚本 [`production/run.sh`](production/run.sh) 依次跑 `seed → dry → merge → wrongtype → down → restore → merge(restore 后)`；退出码：`seed/dry/merge/restore` 为 0，`wrongtype` 为 3（键类型被改坏），`down` 为 2（连不上 Redis），`merge(restore 后)` 为 3（键不存在）。完整真实回显见 [`raw/local-production.txt`](raw/local-production.txt) 与 [`raw/remote-production.txt`](raw/remote-production.txt)，两端逐字一致。

```text
$ redis-cli -p 56386 info server | grep redis_version
redis_version:7.4.1
$ ./luban256-prod -mode merge
G-Counter 合并值=13（R0=1 R1=10 R2=2）
OR-Set x：add={a1,b1} rm={a1} 可见=true
OR-Set y：add={a2} rm={} 可见=true
OR-Set 合并可见=[x y]
写回 luban256:merged = map[gcounter:13 orset:x,y]
```

可退：`-mode restore` 只删 `ownKeys` 里列出的 `luban256:` 前缀键，不碰 Redis 里其它数据；`-mode dry` 只读不写。远程复核只新建 `/tmp/luban256-review-20261213/` 与容器 `luban256-redis`，未删任何远程已有对象；远程没有 go-redis 模块缓存，用本机 Go 1.27.1 交叉编译 `GOOS=linux GOARCH=amd64` 的二进制传过去执行。

## 注意

- 演示用共享 Redis 当副本交汇点，它替读者省掉「搭三台机器」的麻烦；真实多主系统里状态在每个副本本地，同步由复制协议负责。
- `WRONGTYPE` 是脚本故意把 `luban256:orset:add:x` 写成字符串制造的，不是 Redis 7.4.1 的偶发行为；`restore` 会把它一起删掉。

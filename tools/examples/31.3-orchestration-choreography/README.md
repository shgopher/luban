# 31.3 编排 vs 协同：同一组数据的两层演示

两层用同一组输入：**5 步 Saga**（`order_placed → stock_reserved → payment_succeeded → ship_prepared → notify_sent`），外加 **4 步失败场景**（最后一步 notify 失败，应逆序补偿 `cancel_ship, refund, release_stock`）。本机 macOS arm64 / Go 1.27.1 与远程 Linux x86_64（1 vCPU、Linux 6.8.0-48）/ Redis 7.4.1 都实跑过，回显在 `raw/`。

## 计数口径（两层一致）

消息数按**投递次数**计：一条事件发布给 k 个订阅者，算 k 条消息。

- 编排：1 条触发 + N 条命令 + N 条回复，每条恰好 1 个订阅者 → `1 + 2N` 条。
- 协同：第 i 步事件被它后面的 N−1−i 步订阅，外加 1 个审计订阅者 → `N + (N−1) + … + 1 = N(N+1)/2` 条。

N=5 时编排 11、协同 15；N=6 时 13 vs 21。这不是 broker 的吞吐基准，是**订阅关系数量**的账：编排的收件人写在状态机里（线性），协同的收件人散在各订阅者里（平方）。

## 原理版：整数算账，不装任何组件

`principle/main.go` 只用标准库。把消息量公式和 4 步补偿路径写成函数，`go run` 就能看到 11/15、3/3 与 2/3 的对照。

```bash
cd principle && go run .
```

真实回显：`raw/principle-raw.txt`。输出是确定的整数，不随机器漂移。

## 生产版：真 Redis Pub/Sub + 真状态落库

`production/main.go` 用 `github.com/redis/go-redis/v9 v9.24.1` 连真实 Redis 7.4.1。`PUBLISH` 的返回值是**实际收到这条消息的订阅者数**，所以投递数不是编的，是 broker 回的。

```bash
# 先起 Redis（本机 56379，或远程容器 -p 56379:6379）
redis-server --port 56379 --save '' --appendonly no

cd production
go run . -addr 127.0.0.1:56379 -mode choreography -saga c1
go run . -addr 127.0.0.1:56379 -mode orchestration -saga o1
go run . -addr 127.0.0.1:56379 -mode orchestration -saga o2 -crash-after 2 || true  # 失败路径一：协调者崩溃，exit 3
go run . -addr 127.0.0.1:56379 -mode orchestration -saga o2                       # 从 Redis 状态续跑
go run . -addr 127.0.0.1:56379 -mode orchestration -saga o3 -dry-run              # 可退：只打印计划
go run . -addr 127.0.0.1:56380 -mode orchestration -saga o4 # 失败路径二：连不上 broker
go vet ./...
```

本机与远程的完整回显：`raw/production-remote-raw.txt`。关键几行：协同 5+4+3+2+1=15，编排 trigger 1 + 5×2=11；协同失败阶段 `notify.failed` 只投递 1 条（只有审计订阅者），只补偿 2/3；编排 `HSET next=3` 落 Redis，崩溃后从 `next=3` 续跑，补偿 3/3。

## 远程怎么跑

服务器 `root@189.24.91.75`（Linux 6.8.0-48，Go 1.24.5，1 vCPU/1.9G）上已有 `luban313-redis` 容器（redis:7.4.1-alpine，映射 56379），只创建、未删除任何既有容器或数据。生产程序用本机 Go 1.27.1 交叉编译 `GOOS=linux GOARCH=amd64` 后传过去执行（`go-redis v9.24.1` 要求 Go 1.26+，远程 Go 1.24.5 不负责编译，只跑二进制）。连不上 broker 的失败路径用 56380 端口复现，回显里带 `connection refused` 和「缺什么条件」。

## 浮动说明与边界

- 投递数是确定性整数，不漂；本机与远程逐字一致。
- 这是一个**计数与机制演示**，不是 broker 性能基准；真实系统里订阅关系比这里更复杂，但“编排线性 / 协同平方”的形状不变。
- 编排的状态用 Redis Hash 存 `next`，只为讲清“状态落库 → 崩溃可续跑”；生产里应换成熟的工作流引擎（Temporal 等），别照抄这个最小演示上生产。
- Redis 容器与二进制都是**新建**的，没有删除或改动任何既有对象。

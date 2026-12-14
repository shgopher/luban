# 28.4 服务编排与编制：durable timer 与在途版本钉住的两层演示

两层讲同一件事的两个侧面，输入同源：**4 步报销工作流**（v1 三步 `预留库存→扣款→发货`，v2 插入人工审批变四步）。本机 macOS arm64 / Go 1.27.1 与远程 Linux x86_64 / Redis 7.4.1 都实跑过，回显在 `raw/`。

- **原理版**回答「定时器为什么要落盘、在途实例为什么要钉版本」：纯标准库，20–40 行，`go run` 就能跑，用逻辑时刻 t 输出确定的文本。
- **生产版**回答「真实组件里这两件事怎么实现」：真 Redis 7.4.1，ZSET 存定时器、Hash 存流程状态，`PUBLISH/SUBSCRIBE` 这套本节不用——本节的主场是**业务工作流的人工节点**，与 31.3 的消息账分工。

## 原理版：不装任何组件

```bash
cd principle && go run .
```

真实回显：`raw/principle-raw.txt`。输出是确定的文本，不随机器漂。它演示两件事：

1. `time.After` 这类内存定时器在进程重启后清零；写进持久化 `store` 的到期时刻还在，扫一下就能触发。
2. 实例 A 启动时钉住 v1，定义升级到 v2 后仍按 v1 走下一步；新实例 B 按 v2 走。

## 生产版：真 Redis ZSET + Hash

`production/main.go` 用 `github.com/redis/go-redis/v9 v9.24.1` 连 Redis 7.4.1。逻辑时刻用整数（t=3、t=9）代替真实时间戳，回显跨机器逐字可复现。

```bash
# 先起 Redis（本机 56384，或远程容器 -p 56384:6379）
redis-server --port 56384 --save '' --appendonly no

cd production
go run . -addr 127.0.0.1:56384 -case timer          # durable timer：重启后仍能触发
go run . -addr 127.0.0.1:56384 -case version        # 在途版本钉住
go run . -case dry-run                              # 可退：只打印计划，不写 Redis
go run . -addr 127.0.0.1:56384 -case fail-version   # 失败一：未知流程版本，exit 3
go run . -addr 127.0.0.1:56385 -case timer          # 失败二：连不上 Redis，exit 1
go vet ./...
```

本机与远程的完整回显：`raw/production-remote-raw.txt`。关键几行：进程 2 从 Redis 读回 `status=waiting_approval`，`ZRANGEBYSCORE ... -inf 3` 命中审批定时器、不命中 t=9 的发货超时，触发后 `status=escalated`；实例 A 读到 `version=1` 走「扣款」，新实例 B 读到 `version=2` 走「主管审批」。

## 远程怎么跑

服务器 `root@189.24.91.75`（Linux 6.8.0-48，Go 1.24.5，1 vCPU/1.9G）上新建 `luban284-redis` 容器（redis:7.4.1-alpine，映射 56384）。`go-redis v9.24.1` 要求 Go 1.26+，远程 Go 1.24.5 不负责编译，用本机 Go 1.27.1 交叉编译 `GOOS=linux GOARCH=amd64` 后传二进制执行。连不上 Redis 用 56385 端口复现，带 `connection refused` 与「缺什么条件」。

## 浮动说明与边界

- 定时器 score 与流程状态都是确定值，不漂；本机与远程逐字一致（`connection refused` 行的时间戳除外）。
- 这是**机制演示**，不是工作流引擎性能基准；真实系统要用 Temporal / Camunda，别照抄这个最小 ZSET 定时器上生产。
- 演示用的 Redis 容器与二进制都是**新建**的，未删除或改动任何既有对象。

# 22.4 部分同步模型 · 示例区

对应正文：[22.4 部分同步模型](../../../v2/L1-分布式原理/22-故障模型与理论边界/22.4-部分同步模型.md)

## 两层演示各证明什么

| 层 | 回答的问题 | 依赖 | 证据 |
|---|---|---|---|
| 原理版 | GST 何时到来，共识何时能决定；超时错开有什么用 | 只有 Go 标准库 | `principle/raw.txt` |
| 生产版 | 延迟超过超时时为什么不能用超时判定；延迟回到界内后互斥租约怎么稳定收敛 | 真实 MySQL 8.0.46 + Go | `production/raw.txt` |

两层的判定规则相同：**延迟 ≤ 超时才允许判定，> 超时就放弃**。延迟数值是两组量纲——原理版按「步」计，生产版按毫秒计；正文已标注，不把两组数字当成同一组。

## 跑法

```bash
# 原理版：不需要 go.mod，不需要网络
cd principle && go run main.go | tee raw.txt

# 生产版前置：本机或远程起一个 MySQL 8.0.46，映射端口 13350
docker run -d --name luban224-mysql -p 13350:3306 \
  -e MYSQL_ROOT_PASSWORD=luban249Qa mysql:8.0.46

# 生产版：先编译成二进制再跑，go run 会把退出码包成 1
cd production
go build -o luban224 .
./luban224                         > raw.txt            # 三场景，rc=0
./luban224 -dry-run                > dry-run.txt        # 不连库，不写库，rc=0
./luban224 -dsn 'root:wrong@tcp(127.0.0.1:13350)/lab224?parseTime=true' > fail-dsn.txt 2>&1   # rc=2
./luban224 -table missing_lease_224 > fail-table.txt 2>&1 # rc=3
```

环境变量 `LUBAN224_DSN` 可替代默认的演示 DSN。示例使用自建演示实例与演示口令，不接触任何既有数据。

## 真实输出

原理版（`principle/raw.txt`，本机 Go 1.27.1 / Darwin 与远程 Go 1.24.5 / Ubuntu 24.04.1 逐字一致）：

```text
=== 决定时刻 vs GST（观察窗口 200 步，GST 后收敛开销 0 步）===
GST=  0（第 0 步起延迟有界）  决定步=  0
GST= 50（第 50 步起延迟有界）  决定步= 50
GST=150（第 150 步起延迟有界）  决定步=150
GST=250（超出观察窗口）          观察窗口内未决定

=== 超时是否错开（三个候选者，首轮）===
固定超时 150/150/150：同时超时 3 个 => 选票分裂，空转 1 轮
随机超时 150/220/280：最早醒来 n1（150ms）=> 1 轮选出 leader
```

生产版关键回显（`production/raw.txt`，两端 sha1 均为 `770051de07b686f011422d36639d7cc84d46cad0`）：

```text
n1 attempt t=150ms too_slow=1 (delay=300ms > timeout=150ms) winner=none
n1 attempt t=150ms won=1 term=1
n2 attempt t=220ms lease_held_by=n1
结果：decisions=1 winner=n1 term=1
```

失败路径真实回显：`production/fail-dsn.txt`（`Error 1045`，rc=2）、`production/fail-table.txt`（`Error 1146`，rc=3）；可退路径 `production/dry-run.txt`（rc=0，零写入）。远程同名回显分别在 `raw-remote.txt`、`fail-dsn-remote.txt`、`fail-table-remote.txt`、`dry-run-remote.txt`。

## 假设与边界

- 原理版的「GST 一到就决定」把收敛开销取 0，是理想化；真实共识还要一到两轮消息，生产版用租约表把这段开销显式落库。
- 生产版的租约表用 `UPDATE ... WHERE lease_until < ?` 做互斥，等价于数据库提供的原子比较；它不是 Raft 的完整实现，完整日志复制见 21.6。
- 「延迟超过超时就放弃」在程序里是显式判定；真实系统不会打印 `too_slow`，而是表现为反复选举超时、无 leader——正文把这层对应关系写明。
- 回显用模拟时钟（毫秒整数），不用墙上时间，跨机器可逐字比对；只有 MySQL 报错里的来源 IP 会随运行位置变化（本机 `192.168.65.1`，远程 `172.17.0.1`）。
- 远程验证只新建了 `/root/luban224-remote-20261213/`、容器 `luban224-mysql`、库 `lab224` 与表 `leader_lease_224`；未删除、未改动任何既有对象。用户提供的 SSH 密码未使用、未落盘（公钥 BatchMode 直连）。

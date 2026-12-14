# 23.6 happened-before 关系 · 示例区

对应节：[23.6 happened-before 关系](../../../v2/L1-分布式原理/23-时间、顺序与因果/23.6-happened-before关系.md)

两层演示用**同一组 8 个事件**（P1: e1,e2,e3；P2: f1,f2,f3；P3: g1,g2），程序顺序边 5 条（e1→e2→e3、f1→f2→f3、g1→g2），消息边 2 条（e2→f2、f3→g2）。两层的输出矩阵与并发对数（12/28，43%）必须逐字一致。

## 原理版：纯 Go 求图上的传递闭包

不装任何组件，`go run` 就能跑；只用边表 + DFS 求可达性，对应三条规则。

```bash
cd principle && go run .
```

- 源码：`principle/main.go`（不依赖任何第三方包）
- 真实回显：`raw/principle-local-2026-12-13.txt`（本机 macOS / Go 1.27.1）
- 远程复跑：因远程主机内存耗尽（可用约 120MB），sshd 在 banner 阶段超时，`go run` 未能完成；缺的条件是远程可用的内存（≥ 约 300MB）。本机结果完整可复跑，两层一致性用生产版本的机/远程比对补足。

## 生产版：真实 MySQL 8.0.46 + 递归 CTE

把事件/边/向量时钟落进真实 MySQL，用 `WITH RECURSIVE` 求传递闭包（规则 3），读回向量时钟逐分量比较。

前置：MySQL 8.0.46（递归 CTE 需 8.0+），库 `lab236`。默认 DSN 指向本机 `127.0.0.1:13360`，口令可用环境变量或 `-dsn` 覆盖。

```bash
cd production
go build -o /tmp/hb236-prod . && go vet ./...
/tmp/hb236-prod -seed          # 建表并写入本实验自有数据（只写 hb236_* 表）
/tmp/hb236-prod                # 递归 CTE 判定 + 向量时钟比较
/tmp/hb236-prod -dup-edge      # 失败路径：重复消息边撞主键 → rc=3
/tmp/hb236-prod -dsn 'root:wrong@tcp(127.0.0.1:13360)/lab236?parseTime=true'  # rc=2
/tmp/hb236-prod -dry-run       # 可退：不连库不写库，打印步骤 → rc=0
```

- 源码：`production/main.go`、`go.mod`、`go.sum`（`github.com/go-sql-driver/mysql v1.9.3`）
- 本机回显：`raw/prod-seed-local-2026-12-13.txt`、`raw/prod-run-local-2026-12-13.txt`、`raw/prod-fail-baddsn-local-2026-12-13.txt`、`raw/prod-fail-dup-local-2026-12-13.txt`、`raw/prod-dryrun-local-2026-12-13.txt`
- 远程回显：`raw/prod-run-remote-2026-12-13.txt`（Linux / Go 1.24.5 / MySQL 8.0.46，复用已有容器 `luban249-mysql`，DSN 用 `-dsn` 覆盖为远程端口）、`raw/prod-fail-baddsn-remote-2026-12-13.txt`、`raw/prod-fail-dup-remote-2026-12-13.txt`、`raw/prod-dryrun-remote-2026-12-13.txt`
- 两端比对：关系矩阵与向量时钟比较段落逐字 `diff` 一致（错误口令的 IP 随环境变化，属正常浮动）。

## race detector：Go 内存模型的证据

```bash
cd racecheck && go run -race main.go
```

- 源码：`racecheck/main.go`（无同步的 `x` + 有同步的 `y` 对照）
- 本机回显：`raw/race-local-2026-12-13.txt`（macOS / Go 1.27.1，`Found 1 data race(s)` + `exit status 66`；地址、goroutine 编号、行号偏移每次不同，固定的是这两句与退出码）
- 远程复跑：同原理版，因远程内存耗尽 sshd banner 超时未能完成；缺的条件是远程可用内存。本机已完整复跑。

## 浮动说明

- 数据表 `hb236_*` 与库 `lab236` 为本实验自建；`-seed` 只 `TRUNCATE` 这三张自有表，不删改任何既有对象。
- 错误口令回显里的客户端 IP（`192.168.65.1` / `172.17.0.1`）随网络环境变化，不影响结论。
- race 报告里的内存地址、goroutine 编号、行号偏移、两行 `读到` 的先后每次不同；固定的是 `WARNING: DATA RACE`、`Found 1 data race(s)` 与退出码 66。

## 远程环境记录

用户提供的远程服务器 `root@189.24.91.75`（Linux 内核 6.8 / Go 1.24.5 / Docker 29.10.2，总内存 1968MB、可用约 120MB）。本实验只创建：库 `lab236`、`hb236_event`/`hb236_edge`/`hb236_clock` 三张表、目录 `/root/luban236-hb/`。**未删除任何既有远程对象**；口令未写入仓库，连接走既有公钥。

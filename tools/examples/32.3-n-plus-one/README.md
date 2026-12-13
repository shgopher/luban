# 32.3 读写模型分离：N+1 与批量取的代价

两层演示用同一组数据：**5000 张订单、500 个买家**。本机 macOS arm64 / Go 1.27.1 与远程 Linux x86_64（1 vCPU）/ Go 1.27.1 都实跑过，回显在 `raw/`。

## 原理版：内存里 N+1 被掩盖

`principle/main.go` 只用标准库的 slice 与 map，不装任何数据库。把「每张订单查一次买家」和「一次批量取回再本地拼装」都摆成 map 查找，看到的是**同量级耗时**——这正是小数据里 N+1 不易暴露的原因。

```bash
cd principle && go run .
```

真实回显：`raw/principle-raw.txt`。数据规模固定（5000/500），耗时随机器漂移，看「两者同量级」这个结论，不看末位数字。

## 生产版：真 SQLite + 可调网络往返

`production/main.go` 用纯 Go 驱动 `modernc.org/sqlite v1.64.0` 建内存库，真建表、真插 5000/500 行、真跑 SQL。两种做法：

- N+1：一条列表查询取回订单（含 `buyer_id`），再对每单发一条 `SELECT name FROM buyer WHERE id = ?`——共约 5001 条 SQL。
- 批量：一条 `JOIN` 把订单字段和买家名字打平，一次取回 5000 行——1 条 SQL。

```bash
cd production
go mod tidy                          # 首次拉 modernc.org/sqlite v1.64.0
go run .                             # --rtt=0：无网络延迟的对照
go run . -rtt 200us -deadline 500ms  # 加 0.2ms 往返 + 500ms 预算：N+1 超时、批量 OK
go run . -page 20 -rtt 200us         # 分页 20 行、每行补 4 字段：81 条 SQL vs 1 条
go vet ./...
```

参数：`-rtt` 每次查询的固定网络往返；`-deadline` 查询预算，超了打 `DEADLINE_EXCEEDED`（失败路径一）；`-page N` 只取 N 行、每行补查 4 字段（失败路径二，复现正文 Q7「分页 20 条也是 N+1」）。真实回显：`raw/production-raw.txt`（含本机与远程两档、三条路径）。

## 为什么有 `--rtt`

线上数据库不在本机，每次查询有网络往返时延（RTT，Round-Trip Time，一个请求发出到收到响应的时间）。本机内存库里一次查询只有几十微秒，N+1 的 5000 次仍可能只有十几毫秒，读者会以为「没那么慢」。`--rtt 200us` 把每次查询额外压 0.2ms（线上一个常见量级），于是 5001 次约 1 秒——这就是正文那张「真实 DB 约 1000ms」模型的由来，现在是**可复跑的命令**而不是口算。

## 浮动说明

- 耗时是墙钟时间，随机器负载漂移；倍数（N+1 是批量的几百到上千倍）量级稳定，具体数字看 `raw/` 那一次真实回显。
- 远程 Linux 是 1 vCPU，同样代码比本机慢，`rtt=200us` 档约 6 秒；**比值形状一致**，不是同一组数字，正文按「量级」引用。
- 依赖钉死：Go 1.27.1、`modernc.org/sqlite v1.64.0`。程序只在内存里建自己的表，不写文件、不删任何对象。

# 24.5 Saga：可运行示例

对应正文：[24.5 Saga：编排、协同与补偿](../../../../v2/L1-分布式原理/24-分布式事务/24.5-Saga.md)。

目录里只有两层演示和真实回显，没有伪代码：

- `principle/`：不依赖任何外部组件，`go run` 就能走完顺序执行、逆序补偿、补偿失败告警、向前恢复三个场景。
- `production/`：真 MySQL 8.0.46 + `database/sql` + `github.com/go-sql-driver/mysql v1.9.3`，把 `STARTED` / `DONE` / `DEAD` 落在三张表里，重放靠数据库唯一键幂等。
- `raw/`：本机与远程的原始回显，文件名即环境；正文里的输出从这里摘录。

## 跑法

```bash
# 原理版：不需要 Docker / MySQL
cd principle && go run .

# 生产版：先起一个 MySQL 8.0.46（本机端口 13345 未被占用时）
docker run --rm -d --name luban245-mysql -p 13345:3306 \
  -e MYSQL_ROOT_PASSWORD=saga245root -e MYSQL_DATABASE=saga245 \
  -e MYSQL_USER=saga -e MYSQL_PASSWORD=saga123 mysql:8.0.46
cd production
go run .                        # 正常路径 + 补偿三次失败进 DEAD
go run . --dry-run              # 可退：只打印计划，不连库不写行
SAGA_DSN='saga:saga123@tcp(127.0.0.1:1)/saga245?parseTime=true' \
  go build -o /tmp/luban245-saga . && \
  SAGA_DSN='saga:saga123@tcp(127.0.0.1:1)/saga245?parseTime=true' /tmp/luban245-saga
                                # 失败路径：拒连，退出码 2
```

`--dry-run` 在程序最前面返回，不连接数据库；默认 DSN 可用 `SAGA_DSN` 覆盖。程序只 `CREATE` / `INSERT IGNORE` / `UPDATE` 自己建的三张表，不删任何表、行或库。

## 真实回显

原理版（`raw/local-principle.txt` 与 `raw/remote-principle.txt` 逐字一致）：

```
== 场景 1：第 3 步失败 ==
✓ 预订机票
✓ 预订酒店
✗ 租车 失败：车辆已租完
↩ 预订酒店 已补偿
↩ 预订机票 已补偿
结果：COMPENSATED / 车辆已租完

== 场景 2：补偿自己失败 ==
✓ 创建订单
✗ 核销优惠券 失败：券已被核销
⚠ 创建订单 补偿失败：订单库主从延迟 → 死信 + 告警
结果：COMPENSATED / 券已被核销

== 场景 3：向前恢复 ==
↻ 支付 第 1 次失败：支付网关 503
↻ 支付 第 2 次失败：支付网关 503
✓ 支付
结果：DONE / <nil>
```

生产版（`raw/local-production.txt` 与 `raw/remote-production.txt` 逐字一致）：

```
== 崩溃恢复与幂等补偿 ==
崩溃现场：instance=RUNNING / step-1=DONE / step-2=STARTED
重放 step-2：DONE；流水 2 → 2（幂等键挡住重复执行）
第 1 遍补偿：流水 2 → 4
第 2 遍补偿：流水 4 → 4

== 失败路径：补偿三次都失败 ==
↳ 第 1 次补偿失败：订单库主从延迟
↳ 第 2 次补偿失败：订单库主从延迟
↳ 第 3 次补偿失败：订单库主从延迟
saga_step_log：step-1 = DEAD（进死信 + 告警，不再自动重试）
```

失败路径与可退（`raw/local-fail-dsn.txt`、`raw/local-dry-run.txt`）：

```
ERR 连接失败：dial tcp 127.0.0.1:1: connect: connection refused
退出码=2

dry-run：只打印计划，不连库、不写任何行
计划：1) 建三张表  2) 造 STARTED 崩溃现场  3) 重放并写 DONE  4) 逆序补偿两遍  5) 三次失败进 DEAD
退出码：0（可在发布前核对步骤，不产生副作用）
```

## 环境与浮动说明

- 本机：macOS / Go 1.27.1 / Docker 29.9.2 / mysql:8.0.46。
- 远程：Linux 6.8 / Go 1.24.5 / Docker 29.10.2 / mysql:8.0.46；源码只写到新建目录 `/root/luban245-saga-20261213/`，新建容器 `luban245-mysql`（端口 13345），**未删除任何既有远程对象**。
- 两端 `go vet ./...` 均无告警；四份回显去掉环境行后逐字一致。
- 不会漂的量：步骤顺序、补偿顺序、流水行数（2→2、2→4、4→4）、`DEAD` 状态、退出码 2 / 0。
- 会漂的量：建表与连接耗时、`updated_at` 的具体时间；正文不引用这些数字。

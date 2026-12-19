# 61.6-batch-stream-unified：批流一体的原理版与生产版

对应节：[61.6 批流一体：同一套表与 SQL，为什么还要两套引擎](../../../v2/L4-组件与技术/61-大数据处理/61.6-批流一体.md)。

两件交付物：

- **原理版** `principle/main.go`：纯 Go 标准库（Go 1.27.1，`GO111MODULE=off`），模拟一小时窗口里的迟到事件（5% 迟到、1–600s 均匀延迟），以及批间隔成本曲线、增量 vs 全量重算三笔账。
- **生产版** `prod/*.sql`：MySQL 8.4.3 上的一张事实表 `fact_orders`、两条写入链路（批全量重算 `agg_batch` vs 流 upsert `agg_stream`），含三条真实失败路径（关窗丢迟到、非幂等累加、无版本守卫覆盖）和可执行回滚。

## 验证环境

- 远程 Ubuntu 24.04.1 LTS（`Linux 6.8.0-48-generic x86_64`）+ Docker 29.10.2（用户提供的 `189.24.91.75`）。
- 原理版镜像：`golang:1.27.1-bookworm`（Go 1.27.1；远程实跑得到 360,000,000 / 358,564,500 / 1,435,500 等数字；另在本机 Docker 同镜像 arm64 复跑并输出千分位格式，数字逐项一致）。
- 生产版镜像：`mysql:8.4.3`（MySQL Community Server 8.4.3）。
- 远程机为 1 核 2 GB 共享高负载环境（验证时 load average 20–30），MySQL 启动与 Go 编译偏慢；只创建了 `luban616-mysql` 容器和 `/root/luban616-20261218` 目录，验证后已清理，未删远程既有内容。

## 原理版跑法

```bash
cd principle
docker run --rm --name luban616-go --network none \
  -v "$PWD":/work -w /work golang:1.27.1-bookworm \
  sh -c 'gofmt -l . && GO111MODULE=off go vet main.go && GO111MODULE=off go run main.go'
```

真实输出（远程原始回显见 [`raw/00-principle-remote.txt`](raw/00-principle-remote.txt)，数字无千分位；带千分位的同镜像本机复跑见 [`raw/00-principle-local.txt`](raw/00-principle-local.txt)，两组数字逐项一致）：

```text
== 1) 同一窗口、同一指标：不同关窗口径的结果 ==
事件时间窗口 [0,3600)s，T+1 全量算出的总额 = 360,000,000 元
关窗口径                    看板时点(s)   指标值(元)      差异
批 T+1 全量重算             5400          360,000,000     0.00%
流 水位10s 无容错           3610          358,564,500     -0.40%
流 水位60s 无容错           3660          358,799,700     -0.33%
流 水位600s 无容错          4200          360,000,000     0.00%
流 水位10s+upsert 关窗时    3610          358,564,500     -0.40%
流 水位10s+upsert 收敛后    4200          360,000,000     0.00%
水位 10s 少算 1,435,500 元；把水位拉到 600s 只买到 0.40% 的修正，却让看板晚 590 s

== 2) 新鲜度 / 日成本曲线（日增 86.4GB；批只扫新增窗口） ==
配置                  最坏新鲜度    每日次数    单次成本(元)   日成本(元)
流 常驻 + 水位10s     11s           —           —              720
批 每 60 分钟         3780s         24          6.072          146
批 每 15 分钟         1080s         96          6.018          578
批 每 5 分钟          480s          288         6.006          1,730
批 每 1 分钟          240s          1440        6.001          8,642
每小时批的固定成本占比 = 98.8%；频率翻倍，新鲜度收益递减、日成本近似翻倍
成本交叉点：批间隔 722s（12.0 分钟）时两条成本线相等；比这更快，常驻流更便宜

== 3) 增量合并 vs 全量重算（历史 180 天，日增 86.4GB） ==
  方案              扫描量(GB)     耗时       成本(元)
  全量重算          15552.0        2.18h      317
  增量合并          176.8          2.5m       9.54
  扫描量比 88.0x，成本比 33.2x，耗时比 52.8x
  每天全量 = 9,511 元/月；增量 + 每月一次全量对账 = 603 元/月，省 93.7%
```

参数集中在 `main.go` 顶部常量：`evPerSec=1000`、`bytesPerEv=1000`、`amount=100`、`lateRatio=0.05`、`lateMax=600`、`jobFixed=6.0`、`scanYuanGB=0.02`、`scanGBPS=2.0`、`streamYuanH=30.0`、`historyDays=180`。改任一常量即可看结论如何缩放；随机种子固定为 7，结果可复现。

## 生产版跑法

```bash
docker run -d --name luban616-mysql --memory 900m \
  -e MYSQL_ROOT_PASSWORD=pass mysql:8.4.3

# 等 MySQL 8.4.3 就绪（mysqladmin ping 返回 alive）后：
cd prod
M="docker exec -i -e MYSQL_PWD=pass luban616-mysql mysql -uroot --table"
$M < schema.sql        # 建 fact_orders / agg_stream / agg_batch / order_state
$M < seed_initial.sql  # 灌入关窗前已到达的 35,860 行（3,586,000 元）
$M < stream_close.sql  # 水位 10s 关窗：流写出 3,586,000
$M < late_arrival.sql  # 迟到的 140 行写入同一张事实表（总计 36,000 行 / 3,600,000 元）
$M < reconcile.sql     # 批全量重算并与流对账：diff=14,000 元，0.39%
$M < upsert.sql        # 流重算并 upsert（连跑两遍验证幂等）：diff=0
$M < fail_drop.sql     # 失败路径 A：关窗丢迟到
$M < fail_double.sql   # 失败路径 B：累加非幂等，重放两次多 14,000 元
$M < fail_version.sql  # 失败路径 C：无版本守卫覆盖状态
$M < rollback.sql      # 可退：模拟误写 999,999，对账发现 -72.22%，从备份恢复
```

生产版数据与原理版是**两组按比例缩小的数据**：每窗口 36,000 条（每秒 10 条、单价 100 元、共 360 万元），5% 迟到（1,800 条），延迟由 `((order_id * 37) % 600) + 1` 秒确定生成，关窗前到达 35,860 条，关窗后 140 条。原理版是每秒 1000 条、每小时 3.6 亿元，随机延迟；差异比例同量级（0.40% vs 0.39%）。

真实输出（原始回显见 [`raw/01-prod-remote.txt`](raw/01-prod-remote.txt)）：

```text
===SEED===
| initial_rows | initial_gmv |
|        35860 |  3586000.00 |
===CLOSE===
| stream_close_w10 | 2026-11-20 00:00:00 | 3586000.00 |
===LATE===
| rows_after_late | gmv_after_late |
|           36000 |     3600000.00 |
===RECONCILE===
| stream_gmv | batch_gmv  | diff_yuan | diff_pct |
| 3586000.00 | 3600000.00 |  14000.00 |     0.39 |
===UPSERT===
| stream_gmv | batch_gmv  | diff_yuan |
| 3600000.00 | 3600000.00 |      0.00 |
===FAIL_DROP===
| drop_late | 3586000.00 | 3600000.00 |  14000.00 |     0.39 |
===FAIL_DOUBLE===
| delta_yuan = 14000.00；after_first_apply = 3600000.00；after_replay_same_batch = 3614000.00，over_by = 14000.00 |
===FAIL_VERSION===
| plain_upsert_old_event = created / 1 |
| guarded_upsert_old_event = paid / 2 |
| guarded_upsert_new_event = refunded / 3 |
===ROLLBACK===
| corrupted = 999999.00 vs 3600000.00，diff_pct = -72.22 |
| restored  = 3600000.00 vs 3600000.00，diff_yuan = 0.00 |
```

（上面为便于阅读做了压缩，完整表格在 [`raw/01-prod-remote.txt`](raw/01-prod-remote.txt)。）

## 关键点

- MySQL 8.4.3 已弃用 `ON DUPLICATE KEY UPDATE ... VALUES(col)`（Warning 1287）；脚本统一用 `INSERT ... VALUES (...) AS new` 或子查询 `AS new` + `new.col`。
- `upsert.sql` 连跑两遍，第二遍数值不变，证明按主键覆盖是幂等的；`fail_double.sql` 用 `gmv = gmv + @delta` 模拟重复消费，输出 `3,614,000`（多 `14,000`）。
- `fail_version.sql` 用版本守卫 `IF(new.version > order_state.version, ...)`，旧事件 version=1 不覆盖 version=2 的 `paid`，新事件 version=3 的 `refunded` 正常生效。
- 回滚触发条件写在正文：`|stream_gmv - batch_gmv| / batch_gmv > 1%` 持续一个窗口，或人工确认口径错误；恢复命令 `REPLACE INTO agg_stream SELECT * FROM agg_stream_bak`。

## 清理

验证结束后在远程执行：

```bash
docker rm -f luban616-mysql
rm -rf /root/luban616-20261218
```

只清理自建的 `luban616-mysql` 容器和 `/root/luban616-20261218` 目录，未触碰远程服务器既有容器与数据。

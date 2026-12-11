# 46.6-lifecycle：数据生命周期的三层实测

[46.6 数据生命周期](../../../v2/L4-组件与技术/46-数据架构/46.6-数据生命周期.md) 的配套实验包。数据怎么按价值搬家、按期限退场，三个生产组件各跑一遍：MySQL 分区表 DROP PARTITION、MinIO 的 S3 lifecycle 规则、合规级全链路删除脚本。

| 目录 | 是什么 | 依赖 |
|---|---|---|
| `cost/` | 原理层：分层前后的成本计算器（Go，90 行，无外部依赖） | Go 1.24+ |
| `mysql/` | 生产版一：分区表造 120 万行，逐行 DELETE vs DROP PARTITION 三维对比（耗时 / binlog / 空间） | Docker（`mysql:8.0`）、宿主机 `mysql` 客户端 |
| `minio/` | 生产版二：双实例 MinIO，建远端层 + lifecycle 规则，实测转层、过期日期、两条失败路径、可退命令 | `.cache/bin/` 下的 minio + mc（脚本缺失时自动从 GitHub release 下载钉版本） |
| `purge/` | 生产版三：数据分布地图 + 全链路删除脚本（Go），干跑/真删/复查抓残留/失败路径/幂等补跑七步 | Docker（`mysql:8.0`）、minio/mc（同上）、Go 1.24+ |

## 环境

| 项 | 值 |
|---|---|
| MySQL | `8.0.46`（`mysql:8.0` 镜像，`SELECT VERSION()` 实测） |
| MinIO | `RELEASE.2025-02-28T09-55-16Z`（darwin-arm64，GitHub release；MinIO 官方下载站 dl.min.io 2025 年后返回 410，务必从 GitHub release 取） |
| mc | `RELEASE.2025-08-13T08-35-41Z`（darwin-arm64） |
| Go | 1.27.1（darwin/arm64）；`purge` 依赖 `go-sql-driver/mysql v1.9.3`、`minio-go/v7 v7.4.1` |
| 机器 | macOS，Apple M1 |

## 跑法

```bash
cd tools/examples/46.6-lifecycle

(cd cost && go run .)                     # 原理层：分层前后的账
bash mysql/run.sh                          # 生产版一（起删 mysql 容器，约 4 分钟，造数最慢）
bash minio/run.sh                          # 生产版二（本地进程，约 3 分钟，含等待扫描）
bash purge/run.sh                          # 生产版三（Docker MySQL 3467 + 本地 MinIO 9004，约 1 分钟）
```

端口：MySQL 3466（分区实验）/ 3467（删除实验），MinIO 9000+9002（转层）、9004（删除）。被占用时 `PORT=xxxx` / `S3PORT=xxxx` 覆盖。每个脚本结束自清理（`--rm` 容器、`trap` 杀本地进程）；`.cache/` 是二进制与数据目录，可随时删掉重来。

前置条件：

- Docker 能跑 `mysql:8.0`（镜像已在本机；MySQL 初始化约 40 秒，脚本要求连续三次 ping 成功才继续，避开"临时实例已退出、正式实例未起"的缝）。
- `minio`/`mc` 二进制在 `.cache/bin/`，缺失时脚本从 GitHub release 下载（需要外网）；不想下载也可以 `BIN=/path/to/dir` 指向自带二进制的目录。
- 端口 9000/9002/9004 没被别的 MinIO 占着。

## 真实输出（本机跑出，未编辑；完整日志见各节正文与下文节选）

### cost：分层省 85%

```text
全热存储：10240/月
分层存储：1492/月（省 85%）
```

### mysql：DELETE vs DROP PARTITION

```text
=== 路线 A：逐行 DELETE 7 月分区（20 万行）===
deleted_rows	delete_seconds
200000	        1.21
-- binlog 41394913 → 48293797（+6.9 MB）；p202607.ibd 19,922,944 字节不变

=== 路线 B：DROP PARTITION 8 月分区（20 万行）===
drop_seconds
0.915
-- binlog 48293797 → 48294003（+206 B）；p202608.ibd 整个删除
```

另一次测量：DELETE 1.82s、DROP 0.148s——耗时波动大，稳定证据是 binlog 与空间。

### minio：规则 → 转层 → 可退

```text
$ mc ilm rule add hot/app-logs --transition-days 0 --transition-tier WARM --expiry-days 90
Lifecycle configuration rule added with ID `dcdq90b6b0l1ujsuk2k0` to hot/app-logs.

（MINIO_SCANNER_SPEED=fast，第 7 轮 ≈ 70 秒后）
X-Amz-Storage-Class: WARM
Expiration: 2027-03-12 08:00:00 CST (lifecycle-rule-id: dcdq90b6b0l1ujsuk2k0)

$ mc ilm restore hot/app-logs/logs/a.log     # 可退：拉回热层
1/1 object(s) successfully restored.
$ mc ilm rule rm hot/app-logs --id dcdq...   # 可退：删规则
Rule ID `dcdq...` from target hot/app-logs removed.
```

失败路径 A（前缀写错）：规则 `--prefix "old/"`、对象在 `logs/` 下，两轮扫描无任何效果、无报错。失败路径 B（凭证错）：`tier add` 当场报 `The request signature we calculated does not match`。

### purge：七步全链路删除

```text
A 干跑（旧地图 4 落点，partial=false，exit=0）
B 真删（旧地图，exit=0，程序自报"删干净"）
C 复查直接数库 → search_index 剩 4 行（地图漏登记被抓）
D 修地图幂等重跑 → search_index 删 4 行，其余落点报 0
E 桶名写错 → S3 报 "The specified bucket does not exist"，凭证 partial=true，exit=1
F 幂等补跑 → 只删 S3 剩下的 1 个对象，exit=0
G 收尾 → 库 42/43 全 0，桶空，deletion_log 4 条凭证
```

## 浮动说明

- mysql 实验的耗时数字每跑一次都不同（另测 1.82s / 0.148s）；binlog 字节数随版本与行格式微调，量级不变。
- minio 实验的规则 ID、对象 ETag、冷端对象哈希前缀每次都不同；`mc stat` 里 `Expiration` 日期随运行日期移动（规则配的 90 天）。
- purge 实验的 `deleted_at` 时间戳每跑一次都变；各落点 deleted 行数由种子数据固定，换机器跑相同。
- 正文引用的 `>=` 谓词裁剪异常（第一个分区被扫）在 8.0.46 实测成立，升级版本后请重跑 `EXPLAIN` 确认。

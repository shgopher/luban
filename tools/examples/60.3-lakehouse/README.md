# 60.3 数据湖与湖仓一体：可跑示例（Go 原理版 + Spark 3.5.3 / Iceberg 1.6.1 生产版）

对应正文：[60.3 数据湖与湖仓一体](../../../v2/L4-组件与技术/60-数据平台与数仓/60.3-数据湖与湖仓一体.md)。

两层各管一段：原理版用 Go 标准库把「不可变数据文件 + 清单 + 快照提交 + 乐观并发重试」跑出来；生产版用远程 Ubuntu 24.04.1 + Docker 29.10.2 上的 `apache/spark:3.5.3` 和 Iceberg 1.6.1 真跑建表、加列、时间旅行、回滚/恢复、合并小文件、过期快照与三条失败路径。两层不是同一组数据：原理版是 3+2 行 + 并发 1+1 行，生产版是 6 行订单（2026-11-01 到 11-03）。

## 原理版：Go（102 行，纯标准库）

文件：`principle/main.go`（102 行）、`principle/go.mod`（`module example.com/minilake`，`go 1.24`）。

本地/容器跑法：

```bash
cd tools/examples/60.3-lakehouse
gofmt -l ./principle
go vet ./principle
go run ./principle
```

远程验证回显（`production/raw/principle.txt`，远程 Ubuntu 24.04.1 的 Docker 容器 `golang:1.27.1-bookworm`，容器内 `go version go1.27.1 linux/amd64`）：

```bash
docker run --rm -v /root/luban603-20261217:/work \
  -v /root/luban603-20261217/gocache:/root/.cache/go-build \
  -w /work/principle -e GOPROXY=off golang:1.27.1-bookworm \
  bash -c "go version; gofmt -l .; go vet ./...; go run ."
```

真实输出：`gofmt -l .` 无输出、`go vet ./...` 退出码 0、`go run .` 退出码 0：

```text
s1=3 行，s2=5 行；读者固定 s1 仍读到 3 行
并发：base v2；A=s3(第1次成功)，B=s4(第2次成功)；最终 7 行
时间旅行：s1=3 行，s2=5 行
```

## 生产版：Spark 3.5.3 + Iceberg 1.6.1（远程 Docker）

目录：

- `production/step1.sql`：建 `local.db.orders`（`format-version=2`、`PARTITIONED BY (days(ts))`），插 3 行 2026-11-01，查行数与快照；
- `production/step2.sql`：同天再插 1 行、11-02 插 1 行、`ALTER TABLE ADD COLUMN note STRING`、11-03 插 1 行（`note='late'`），查行数、`note` 与 4 个快照；
- `production/step3_time_travel_rollback.sql`：`VERSION AS OF {{S1}}` 时间旅行 → `rollback_to_snapshot` 退回 s1 → `set_current_snapshot` 指回 s4 恢复；
- `production/step4_rewrite.sql`：`rewrite_data_files` 合并 11-01 的 2 个小文件；
- `production/fail_rewrite_minfiles.sql`：`min-input-files=5` 时合并变空操作（`0 0 0 0`）；
- `production/step5_expire.sql`：`expire_snapshots(older_than => TIMESTAMP '{{NOW}}', retain_last => 1)`；
- `production/fail_time_travel_expired.sql`、`production/fail_rollback_expired.sql`：过期后再查历史快照、再回滚；
- `production/run-remote.sh`：按顺序起 8 次 `docker run --rm`（同名复用 `luban603-spark`），收集全部回显。

验证环境：远程 Ubuntu 24.04.1 LTS、内核 6.8.0-48、Docker 29.10.2、1 核 CPU / 1.9 GB 内存；镜像 `apache/spark:3.5.3`（1.56 GB，内含 OpenJDK 11.0.24、Spark 3.5.3）；Iceberg jar：

- `iceberg-spark-runtime-3.5_2.12-1.6.1.jar`，sha256 `87e7184f31ef0caac415bbdfcf1bc4943346a58b98d747dc83434f7139e12acb`
- `iceberg-spark-extensions-3.5_2.12-1.6.1.jar`，sha256 `9d8c949103186cc33bb0deef3dc3d347e83eeceac82ce413846b2b168c2b1780`

跑法（前置：`$WORK` 下放 `production/` 与 `jars/`）：

```bash
WORK=/root/luban603-20261217 bash /root/luban603-20261217/production/run-remote.sh
```

真实结果（本次运行，原始回显在 `production/raw/`）：

1. `step1.txt`：`rows_after_insert_3 3`，快照 `8835365380247125081 append`，`EXIT=0`；
2. `step2.txt`：`rows_now 6`，`note` 读出 `1..5 NULL、6 late`，4 个快照 `8835365380247125081 append / 3362525653436543223 append / 162638095977146563 append / 3506263032835694082 append`，`EXIT=0`；
3. `step3-rollback.txt`：`rows_at_s1 3`、`rows_after_rollback_s1 3`、`rows_after_restore_s4 6`，`EXIT=0`；
4. `step4-rewrite.txt`：`rewrite_data_files` 返回 `2 1 1895 0`，`rows_after_rewrite 6`，新快照 `9182322825457358862 replace`，`EXIT=0`；`files.txt`：`parquet_before_rewrite=4`、`parquet_after_rewrite=5`（旧的两个文件要等过期才删）；
5. `fail-rewrite-minfiles.txt`：返回 `0 0 0 0`，`rows_after_noop_rewrite 6`，`EXIT=0`（静默空操作）；
6. `step5-expire.txt`：`expire_snapshots` 返回 `2 0 0 2 4 0`，`snapshots_left 1`，`rows_after_expire 6`，剩余快照 `9182322825457358862 replace`，`EXIT=0`；`warehouse-tree.txt` 里过期后 `data/` 下为 3 个 Parquet 文件；
7. `fail-time-travel-expired.txt`：`java.lang.IllegalArgumentException: Cannot find snapshot with ID 8835365380247125081`，`EXIT=1`；
8. `fail-rollback-expired.txt`：`org.apache.iceberg.exceptions.ValidationException: Cannot roll back to unknown snapshot id: 8835365380247125081`，`EXIT=1`。

## 两个实跑撞上的坑（都保留原始回显）

- `rollback-not-ancestor.txt`：`rollback_to_snapshot` 只能回退到当前快照的祖先；回滚到 s1 后再拿 s4 调 `rollback_to_snapshot` 会报 `Cannot roll back to snapshot, not an ancestor of the current state: 3506263032835694082`，恢复要用 `set_current_snapshot`。正文「可退」一节按这个真实行为写。
- `expire-noop-older-than.txt`：把 `older_than` 写成本天 0 点（早于这几次快照的提交时刻），`expire_snapshots` 返回 `0 0 0 0 0 0`、快照一个没清；`run-remote.sh` 改为用运行时刻的 UTC 时间替换 `{{NOW}}` 后才真正过期。

## 浮动说明与清理边界

- 快照 id 每次运行都会变（本次正文与 README 用的是 `8835365380247125081 / 3362525653436543223 / 162638095977146563 / 3506263032835694082 / 9182322825457358862`）；重跑后正文里的 id 需要按新回显更新。
- 耗时只属于这次 1 核 1.9 GB 的远程机（每次 `spark-sql` 启动十几秒到几十秒），判据看行数、快照 operation、返回值与退出码，不看秒数。
- 远程验证只在 `/root/luban603-20261217/` 下创建目录、拉取 `apache/spark:3.5.3` 镜像、用 `--rm` 容器（`luban603-spark`）运行；未触碰机器上其他容器、镜像与文件。验证后已清理该目录与镜像，清理回显见 `production/raw/cleanup.txt`（清理后 `luban603` 容器、目录、镜像均无残留）。
- 本地/远程都保留了原始回显文件（`production/raw/*.txt`）；它们由 `run-remote.sh` 生成，正文数字与之一一对应。
# 70.4 互动计数 示例区

## 目录

| 路径 | 内容 | 怎么跑 |
|---|---|---|
| [principle/main.go](./principle/main.go) | 30 行 Go 位图：SETBIT / GETBIT / BITCOUNT 的内部样子（标准库） | `cd principle && go run .` |
| [production/cmd/e1_bitmap](./production/cmd/e1_bitmap/main.go) | bitmap vs Redis SET 内存实测（100 万用户） | `go run ./cmd/e1_bitmap` |
| [production/cmd/e2_pipeline](./production/cmd/e2_pipeline/main.go) | 1000 个对象批量已赞判定：逐个 GETBIT vs pipeline，逐个 GET vs MGET | `go run ./cmd/e2_pipeline` |
| [production/cmd/e3_mysql](./production/cmd/e3_mysql/main.go) | MySQL 唯一键幂等正确版 vs check-then-act 错误版（1000 并发） | `go run ./cmd/e3_mysql` |
| [production/cmd/e4_batch](./production/cmd/e4_batch/main.go) | 100 万点赞事件：逐条 INCR vs 500 事件窗口合批 INCRBY | `go run ./cmd/e4_batch` |
| [production/cmd/e5_drill](./production/cmd/e5_drill/main.go) | 失败路径 1（INSERT IGNORE 重赞）+ 失败路径 2（计数漂移重建）+ 三条可退开关 | `go run ./cmd/e5_drill` |
| [production/cmd/e6_comment](./production/cmd/e6_comment/main.go) | 评论 21500 行：OFFSET vs 游标分页执行计划、软删 | `go run ./cmd/e6_comment` |
| [raw/](./raw/) | 2026-12-18 远程 Ubuntu 24.04 Docker 实跑原始输出 + env.txt | — |

## 起依赖（端口与程序默认值一致）

```bash
docker run -d --name r704 -p 16394:6379 redis:8.10.2
docker run -d --name m704 -p 13390:3306 \
  -e MYSQL_ROOT_PASSWORD=root -e MYSQL_DATABASE=ch70_4 mysql:8.4.13
```

## 环境变量与运行

```bash
cd production
export REDIS_ADDR=127.0.0.1:16394
export MYSQL_DSN='root:root@tcp(127.0.0.1:13390)/ch70_4?parseTime=true&loc=Local&timeout=5s'
go run ./cmd/e1_bitmap    # 之后逐个串行执行 e2 ~ e6
```

**注意**：e1 / e2 / e4 / e5 会 `FlushDB`，e3 / e5 / e6 会清空并重建 `ch70_4` 里的表。请串行执行，不要在同一个 Redis / MySQL 上同时跑两个程序（并行会互相清数据，导致 e4 的校验和失败）。

## 结果对照

- `raw/principle.txt`：原理版位图输出（user 42 → byte 5 bit 2；100 万用户 125000 字节 / 122.1 KiB）
- `raw/exp1_bitmap_vs_set.txt`：位图 131106 B vs SET 32277585 B（246.2× / 258.2×）
- `raw/exp2_pipeline_vs_rtt.txt`：pipeline GETBIT 141.3×、MGET 165.4×
- `raw/exp3_mysql_idempotent.txt`：正确版 1 行 1 计数；错误版 58/68/76 行与 2655 行重复
- `raw/exp4_batch_vs_single.txt`：写命令 25×、耗时 274.8×、总和一致
- `raw/exp5_failure_rollback.txt`：失败路径 1/2 与三条退路输出
- `raw/exp6_comment_cursor.txt`：OFFSET rows=920 vs 游标 rows=20；软删后 999 顶级 + 500 回复
- `raw/exp7_landing_commands.txt`：Redis 五条命令与 MySQL 建表真跑输出

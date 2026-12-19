# 72.2-zones：多时区处理

[72.2 多时区处理](../../../v2/L4-组件与技术/72-国际化与多地域/72.2-多时区处理.md) 的配套代码：Go 写的小程序（纯标准库），加上一份 PostgreSQL 生产验证脚本。

## 跑法

```bash
cd tools/examples/72.2-zones/code

# 原理版：一条墙钟读数对应几个瞬时（gap 0 个 / overlap 2 个 / 平常 1 个）
go run ./cmd/principle-resolve

# 2026 年各时区的切换点与"一天几小时"
go run ./cmd/a-zones

# gap / overlap 在 Go 里的默认行为，以及显式候选解析
go run ./cmd/b-dst && go run ./cmd/b2-resolve

# 同一批瞬时按四种时区日切、15 分钟粒度计数
go run ./cmd/c-daycut

# 时区历史变更（伊斯坦布尔 / 墨西哥城 / 阿拉木图 / Lord Howe）
go run ./cmd/e-history

# 缩写歧义（CST / IST / BST / GMT）
go run ./cmd/f-abbr

# 每天 09:00：+24h 推进 vs 墙钟重算；gap/overlap 的策略与一年触发次数
go run ./cmd/g-sched

# tzdata 加载（要容器才能复现"裸镜像失败"）
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o bins/loadtz-plain ./cmd/e-loadtz
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags timetzdata -o bins/loadtz-embed ./cmd/e-loadtz
docker run --rm -v "$PWD/bins:/bins:ro" alpine:3.20 sh -c '/bins/loadtz-plain; echo exit=$?; /bins/loadtz-embed'
```

Python / Node 的对照（gap 与 overlap 的默认行为）：

```bash
python3 scripts/dst_runtime.py
node scripts/dst_runtime.js
```

## 生产验证：PostgreSQL 16.16

```bash
docker run -d --name pg72 --rm \
  -e POSTGRES_PASSWORD=luban722 -e POSTGRES_DB=luban \
  postgres@sha256:74da1b01945a2d0fa0970e7fdcb172e5b8efc45f87d0ead19be6f95f0c0e663d
docker exec pg72 pg_isready -U postgres
docker cp code/scripts/prod-postgres.sql pg72:/tmp/p.sql
docker exec pg72 psql -U postgres -X -q -f /tmp/p.sql
```

`prod-postgres.sql` 覆盖：同一字面量在三个会话时区的落库差异、`date_trunc` 的会话依赖、`AT TIME ZONE` 显式业务日、gap/overlap 写入规范化、DST 当天小时数、15 分钟采样按 UTC/纽约分桶、业务日对账、双口径比对。

## raw/ 里是什么

正文里的数字都来自这里：

| 文件 | 内容 |
|---|---|
| `principle-resolve.txt` | 原理版：四种墙钟的候选数 |
| `a-zones.txt` | 2026 年切换点 + 每个本地日的小时数 |
| `b-dst.txt` / `b2-resolve.txt` | Go 的 gap/overlap 默认行为；显式候选解析 |
| `b-python.txt` / `b-node.txt` | Python `zoneinfo`（fold=0/1）与 Node 的默认行为 |
| `c-daycut.txt` | 15 分钟采样计数、同一瞬时的四个日期、三种日切聚合 |
| `e-history.txt` | tzdata 历史变更 |
| `e-tzdata.txt` | 裸 alpine 失败 / `-tags timetzdata` 成功 / 体积差 |
| `e-offsets-2026c.txt` / `e-offsets-2026f.txt` | 两份 tzdata 对同一批瞬时的偏移（553 个时区，5 个不同） |
| `f-abbr.txt` | 缩写歧义 |
| `g-sched.txt` | 调度推进方式、gap/overlap 次数、JSON 丢 zone |
| `g-cron.txt` | 容器 `/etc/localtime` 决定 cron 的调度时区 |
| `pg-prod.txt` | PostgreSQL 生产验证全量回显 |
| `pg-pin-timezone.txt` | 连接上钉死会话时区（`PGOPTIONS=-c timezone=UTC`）与不钉死的分桶差异（本地 `postgres:16-alpine`） |
| `d-postgres.txt` | 早期 Postgres 版本的同批实验（保留作对照） |

## 会漂的数

- `g-sched.txt` 里"一年 238 天钟面不是 09:00"取决于起始时刻（2026-01-01 09:00 纽约）与 tzdata 版本；换起始日会变。
- tzdata 版本不同，未来年份的 DST 预测会变（本目录记录的是 Go 镜像 2026c 与 postgres 镜像 2026f）。
- `b-python.txt` / `b-node.txt` 里带 `now` 的字段随运行时刻变化，其余数字固定。
- 二进制体积随 Go 版本与编译目标变化，正文只给"约 +16.9%"这个量级。
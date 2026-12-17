# 56.6 无指责复盘示例

对应正文：[56.6 无指责复盘](../../../v2/L5-工程效能/56-稳定性工程/56.6-无指责复盘.md)

## 原理版

最小 Go 评分器，不依赖数据库或第三方库。

```bash
cd principle
go run .
```

真实输出：

```console
得分：100/100
得分：17/100
```

手工对照：复盘 A 有 5 条合格行动项（50）+ 覆盖 prevent/detect/mitigate（20）+ 至少 3 个带数字时间点（15）+ 无指责词（15）= 100；复盘 B 有 1 条合格行动项（10）+ 只覆盖 detect（7）= 17。原始记录见 `raw/remote-docker.txt`。

## 生产版

用 PostgreSQL 16 建 `action_item` 表，CHECK 拦截空话，视图列出逾期项，最后演示回滚。

```bash
docker run -d --name luban566-pg \
  -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=postmortem \
  -v "$PWD/production:/work" postgres:16-alpine
docker exec -w /work luban566-pg sh run-all.sh
```

脚本会依次执行 `schema.sql`、`seed.sql`、`bad-action.sql`（预期失败）、`overdue.sql`、`rollback.sql`，打印 5 条已写入、空话被 CHECK 拦住、逾期 1 条被视图查出、回滚后表已删除。原始记录见 `raw/postgres.txt`。
# 71.6-poi：POI 与地址库建设

[71.6 POI 与地址库建设](../../../v2/L4-组件与技术/71-地理位置服务/71.6-POI与地址库建设.md) 的配套代码与原始输出。

## 原理版（Go，只用标准库）

```bash
cd tools/examples/71.6-poi/principle
go run .        # 8 条多源 POI → 名字标准化 → 两两打分 → 6 个主 POI（合并 2 条）
```

代码在 `principle/main.go`：全角/半角括号与分店名标准化、二元组名字相似度、50 米距离衰减、电话加分、并查集聚类。原始回显见 `raw/01-principle.txt`（`golang:1.27.1-bookworm`，`--network none`）。

## 生产版（PostgreSQL 16）

```bash
cd tools/examples/71.6-poi/prod
./run.sh        # 起 postgres:16-alpine → 灌 prod.sql → 打印真实输出 → 删容器
```

`prod.sql` 包含：行政区划 / 类目 / 类目别名 / 主 POI / 来源挂靠 / 合并日志 / 重定向 7 张表；`norm_name()`、`dist_m()`、`upsert_poi()`（版本保护 + 粗筛 + 50 米判重）、`merge_pois()`、`resolve_poi()`、`quality_check()`、`parse_admin()`；以及失败与可退路径：旧版本重发被拒、英文名变体人工合并、脏坐标 CHECK 拒绝、质量体检、单条 POI 下线回滚。原始回显见 `raw/02-prod.txt`（PostgreSQL 16.16）。

## raw/

| 文件 | 内容 |
|---|---|
| `raw/01-principle.txt` | 原理版完整输出（标准化、打分、归并结果） |
| `raw/02-prod.txt` | 生产版 PostgreSQL 16.16 完整 `psql` 输出（8 条来源入库、stale、人工合并、地址解析、体检、可退） |
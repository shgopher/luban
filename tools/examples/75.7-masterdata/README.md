# 75.7-masterdata：商品主数据与批次追溯示例

[75.7 商品主数据与批次追溯](../../../v2/L4-组件与技术/75-供应链与物流架构/75.7-商品主数据与批次追溯.md) 的配套代码。分两层：

- `principle/`：纯 Go 标准库，不连数据库；四件事——类目属性校验（必填 / 枚举 / 数值范围 / L→ml 换算）、渠道映射冲突、批次 FEFO 分配（跳过过期 / 冻结 / 不足禁发线、近效预警）、按批次召回影响面。
- `prod/`：PostgreSQL 16.16 可运行生产版：`validate_sku_attrs` + `create_sku`（属性模板驱动校验）、`bind_channel`（渠道编码两条唯一规则）、`fefo_pick`（按到期日升序扣减、跳过过期冻结）、`trace_batch`（召回影响面幂等落 `recall_impact`）、`freeze_batch` / `unfreeze_batch`、`rollback_spu`（SPU 版本回滚）。

## 目录

| 路径 | 内容 |
|---|---|
| `go.mod` | module `github.com/shgopher/luban/tools/examples/75.7-masterdata` |
| `principle/main.go` | 纯 Go：属性模板 4 项校验 5 个 SKU；渠道映射 5 次绑定；FEFO 分配 450 件；批次 B2703 召回 3 张订单 300 件 |
| `prod/schema.sql` | `category`、`attr_template`、`spu`、`spu_version`、`sku`（+`sku_naive` 对照）、`channel_mapping`（部分唯一索引 + 主键）与对照、`batch`（CHECK 效期）与 `batch_naive`、`shipment` 与对照、`recall_impact`；6 个函数 |
| `prod/flow.sql` | 7 段流程：属性校验（缺必填 / 枚举非法 / 超范围拦截，`0.5L` 归一化为 `500ml`）、渠道冲突、批次与 FEFO、召回追溯与幂等、冻结/解冻、SPU 回滚、终态 |
| `run.sh` | 一键复现：原理版 + `postgres:16-alpine` 跑 schema 与 flow，结束删除容器 `luban757-pg` 与 `/tmp/luban757-gocache` |
| `raw/00-env.txt` | 最近一次运行环境（Darwin 24.6.0 arm64 / Docker 29.9.2 / go1.27.1 linux/arm64 / PostgreSQL 16.16） |
| `raw/01-principle.txt` | 原理版真实回显 |
| `raw/02-prod.txt` | 生产版真实回显（含预期报错与 NOTICE 原文） |

## 跑法

需要 Docker（启动 `luban757-pg`，跑完删除）：

```bash
bash run.sh
# 回显写入 raw/00-env.txt、raw/01-principle.txt、raw/02-prod.txt
```

## 实测结论（2026-12-19，本机 macOS Docker 29.9.2）

环境：`go1.27.1 linux/arm64`、PostgreSQL 16.16；`gofmt -l principle` 无输出、`go vet ./principle` 通过；原理版与生产版逐项一致。

- 属性校验：SKU-1001（500ml 白 304 12h）通过；SKU-1002 写 `0.5L` 归一化为 `500ml` 后通过；SKU-1003 缺「容量」、SKU-1004 材质 `201` 不在枚举、SKU-1005 容量 `5000ml` 超 `[200,2000]` 全部被拦。
- 渠道映射：自营 `C-NV-001`、淘宝 `TB-883001`、京东 `JD-556201` 绑定 SKU-1001；`JD-556201→SKU-1002`（一码多绑）与 `JD-556202→SKU-1001`（同一渠道一 SKU 两码）都被拦；无约束对照表照收 3 行。
- FEFO（业务日 2026-12-19，需求 450 件，禁发线 30 天）：跳过 B2611（过期 19 天，60 件）、B2709（冻结 200 件）、B2609（剩 22 天 < 30，80 件）；分配 B2612 120（剩 43 天，近效预警）、B2703 300（剩 102 天）、B2706 30（剩 193 天），合计 450 件；naive 按到期日第一选就是过期的 B2611。
- 召回：批次 B2703 去向 3 张订单（SO-1771 80 已签收、SO-1772 100 已签收、SO-1773 120 在途），合计 300 件、已签收 180 件、在途 120 件；naive 只查已签收只得 2 单 180 件；`trace_batch` 重复调用仍 3 行（幂等）。
- 可退：冻结 B2706 后 `fefo_pick(100)` 报「可用库存不足 0 件」，解冻后分配 B2706 100 件（余 70 件 active）；`rollback_spu('SPU-1000', 1)` 名字回到「保温杯」、版本 3、状态 `draft`；回滚到不存在版本 v9 被拦。
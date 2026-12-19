# 74.6-search-rank：广告检索与排序（召回 → 粗排 → 精排 → 延迟预算）

[74.6 广告检索与排序](../../../v2/L4-组件与技术/74-广告与营销架构/74.6-广告检索与排序.md) 的配套示例，原理版纯 Go 标准库，生产版用 PostgreSQL 16.16 的 GIN 倒排索引与模型版本表。

| 文件 | 说明 |
|---|---|
| `principle/main.go` | 9 条在线广告的倒排索引、三路召回（关键词/人群/向量）、粗排 Top4、精排 pCTR 与 eCPM、粗排截断检查、pCTR 校准、延迟预算与降级 |
| `prod/schema.sql` | `ad`（`terms text[]` + GIN 索引 `ad_terms_gin` + 人群部分索引）、`rank_model`（v1/v2 + 唯一 active）、`rank_config`；函数 `cosine`/`coarse_top`/`fine_rank_from`/`fine_rank`/`set_model` |
| `prod/flow.sql` | 10 条广告 + 5000 条填充；GIN 命中 8 行；三路并集；粗排/精排；三条失败路径（漏 `status=1` 放进下架 ad8、无索引 Seq Scan 扫 5010 行、v2 校准错误 pCTR 翻倍）与回滚 v1 |
| `run.sh` | 一键复现：Docker 内 `gofmt`/`go vet`/`go run`，起一次性 `luban746-pg`（127.0.0.1:15476），跑完删除容器与 Go 缓存 |
| `raw/00-env.txt`、`raw/01-principle.txt`、`raw/02-prod.txt` | 环境、原理版、生产版真实回显 |

## 跑法

```bash
bash run.sh
```

真实回显要点：原理版倒排索引 9 个词项；三路召回 7+3+2 合并去重 8 条（ad1–ad7、ad9）；粗排前 4 为 ad1 5.60、ad2 3.40、ad4 2.50、ad6 2.44；精排 ad1 pCTR 0.0431 / eCPM 34.49 元胜出；粗排截断检查发现 ad3（CPM 12.00 元）本应排第 2 却被截掉；校准 0.03/0.040=0.65 后 ad1 pCTR 0.0280 / eCPM 22.42 元；延迟预算合计 95 ms 余 5 ms，无索引全表扫召回 180 ms 总 250 ms，缓存精排降级 220 ms。生产版 `EXPLAIN` 显示 `Bitmap Index Scan on ad_terms_gin`（小表下加 `SET enable_seqscan=off` 验证索引可用），删索引后 `Seq Scan` 扫 5010 行过滤 5002 行；v2 校准错误 ad1 pCTR 0.1091 / eCPM 87.28 元，回滚 v1 回到 34.49 元；最终在线 5009 条、下架 1 条、仅 v1 active。
-- 06_fail_missing_dim.sql：失败路径——upsert 主键漏掉查询维度 region
USE luban626;

DROP TABLE IF EXISTS gmv_1m_bad_key;
CREATE TABLE gmv_1m_bad_key (
  window_start DateTime,
  region       String,
  gross        UInt64,
  refund       UInt64,
  net          Int64,
  version      UInt32
) ENGINE = ReplacingMergeTree(version)
ORDER BY window_start;   -- 错在这里：主键只有窗口，没有 region

INSERT INTO gmv_1m_bad_key
SELECT window_start, region, gross, refund, net, version FROM gmv_1m;

SELECT 'H1. 漏 region 的表写入 8 行，后台合并后剩几行' AS step;
OPTIMIZE TABLE gmv_1m_bad_key FINAL;
SELECT count() AS rows, sum(gross) AS gross, sum(net) AS net FROM gmv_1m_bad_key;

SELECT 'H2. 逐窗口看：[0,60) 的 east 被 west 覆盖' AS step;
SELECT window_start, region, gross, refund, net, version
FROM gmv_1m_bad_key
ORDER BY window_start;

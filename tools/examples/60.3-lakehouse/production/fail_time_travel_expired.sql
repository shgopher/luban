SET spark.sql.shuffle.partitions=2;

-- 失败路径：快照已被 expire，时间旅行读不到
SELECT count(*) FROM local.db.orders VERSION AS OF {{S1}};
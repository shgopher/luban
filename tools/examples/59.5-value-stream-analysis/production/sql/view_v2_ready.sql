-- 错误口径演示：把「就绪」（等排期）算进增值
CREATE OR REPLACE VIEW v_interval AS
SELECT id, from_state, to_state, ts,
       lead(ts) OVER (PARTITION BY id ORDER BY ts) AS next_ts,
       CASE WHEN to_state IN ('分析','就绪','开发中','评审中','测试中') THEN 'vat' ELSE 'wait' END AS kind
FROM transitions;
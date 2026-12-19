\echo '== 1. 账务借贷平衡：借合计 - 贷合计，应为 0 =='
SELECT COALESCE(SUM(CASE WHEN dc = 'D' THEN amount ELSE -amount END), 0) AS debit_credit_diff
FROM ledger_leg;

\echo '== 2. 总分核对：总账余额(1001) - 明细合计(1001) - 挂账，应为 0 =='
SELECT (SELECT balance FROM gl_total WHERE id = 1)
       - (SELECT COALESCE(SUM(CASE WHEN dc = 'D' THEN amount ELSE -amount END), 0)
          FROM ledger_leg WHERE account = '1001')
       - (SELECT COALESCE(SUM(amount), 0) FROM suspense) AS gl_vs_detail_diff;

\echo '== 3. 幂等键连续性：与上游发号水位线(watermark)比对，缺失应为 0 =='
SELECT count(*) AS legs,
       count(DISTINCT idem_key) AS entries,
       min(split_part(idem_key, '-', 2)::int) AS min_seq,
       max(split_part(idem_key, '-', 2)::int) AS max_seq,
       CAST(:watermark AS int) - max(split_part(idem_key, '-', 2)::int) AS missing_vs_watermark,
       (SELECT count(*) FROM generate_series(
          (SELECT min(split_part(idem_key, '-', 2)::int) FROM ledger_leg),
          (SELECT max(split_part(idem_key, '-', 2)::int) FROM ledger_leg)
        ) g
        WHERE NOT EXISTS (
          SELECT 1 FROM ledger_leg WHERE split_part(idem_key, '-', 2)::int = g
        )) AS gap_count,
       (SELECT count(*) FROM (
          SELECT idem_key, dc FROM ledger_leg GROUP BY 1, 2 HAVING count(*) > 1
        ) d) AS dup_pairs
FROM ledger_leg;
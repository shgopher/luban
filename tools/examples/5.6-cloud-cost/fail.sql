CREATE VIEW bill AS SELECT * FROM read_csv_auto('bill.csv');
CREATE VIEW volume AS SELECT * FROM read_csv_auto('volume.csv');
.mode column
.headers on
SELECT '=== 失败路径A: 没打标签的行按服务归因时凭空消失 ===' AS q;
SELECT ROUND(SUM(amount_usd),2) AS attributed_usd
FROM bill WHERE period='2026-12' AND resource_tag LIKE 'svc/%';
SELECT ROUND(SUM(amount_usd),2) AS total_minus_attributed
FROM bill WHERE period='2026-12' AND resource_tag NOT LIKE 'svc/%';
SELECT '=== 失败路径B: 只盯总账单, 把业务增长误读成成本失控 ===' AS q;
SELECT b.period, ROUND(SUM(b.amount_usd),2) AS bill_usd,
  ROUND(100.0*(SUM(b.amount_usd)/(SELECT SUM(amount_usd) FROM bill WHERE period='2026-11')-1),1) AS bill_growth_pct
FROM bill b GROUP BY b.period ORDER BY b.period;
SELECT v.period,
  ROUND(100.0*(v.orders/(SELECT orders FROM volume WHERE period='2026-11')-1),1) AS order_growth_pct
FROM volume v ORDER BY v.period;
SELECT '=== 失败路径C(真报错): 列名写错 -> Binder Error ===' AS q;
SELECT amount FROM bill LIMIT 1;

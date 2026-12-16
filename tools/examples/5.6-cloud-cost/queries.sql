CREATE VIEW bill AS SELECT * FROM read_csv_auto('bill.csv');
CREATE VIEW volume AS SELECT * FROM read_csv_auto('volume.csv');
.mode column
.headers on
SELECT '=== Q1: 按四维度拆账 (11月 vs 12月) ===' AS q;
SELECT category,
  SUM(CASE WHEN period='2026-11' THEN amount_usd ELSE 0 END) AS nov_usd,
  SUM(CASE WHEN period='2026-12' THEN amount_usd ELSE 0 END) AS dec_usd,
  ROUND(SUM(amount_usd),2) AS two_month_usd
FROM bill GROUP BY category ORDER BY two_month_usd DESC;
SELECT '=== Q2: 总账单 vs 业务量 -> 单位成本 ===' AS q;
SELECT b.period, ROUND(SUM(b.amount_usd),2) AS bill_usd, v.orders,
  ROUND(SUM(b.amount_usd)/v.orders*1000000,4) AS usd_per_1m_orders
FROM bill b JOIN volume v ON b.period=v.period
GROUP BY b.period, v.orders ORDER BY b.period;
SELECT '=== Q3: 12月按服务标签归因 ===' AS q;
SELECT resource_tag, ROUND(SUM(amount_usd),2) AS usd
FROM bill WHERE period='2026-12' GROUP BY resource_tag ORDER BY usd DESC;
SELECT '=== Q4: 影子成本 - UNTAGGED 明细与占比 ===' AS q;
SELECT service, category, usage_qty, unit, amount_usd
FROM bill WHERE period='2026-12' AND resource_tag='UNTAGGED';
SELECT ROUND(SUM(amount_usd),2) AS shadow_usd,
  ROUND(100.0*SUM(amount_usd)/(SELECT SUM(amount_usd) FROM bill WHERE period='2026-12'),1) AS pct_of_dec_bill
FROM bill WHERE period='2026-12' AND resource_tag='UNTAGGED';

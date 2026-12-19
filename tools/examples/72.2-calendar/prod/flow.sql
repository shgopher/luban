\echo == 1. 节假日日历：DE 2026-12-23 起 +3 个工作日 ==
SELECT add_business_days('DE','2026-12-23',3) AS de_plus3;
SELECT add_business_days('US','2026-12-23',3) AS us_plus3;

\echo == 1b. 节日当天与周末判定 ==
SELECT d, is_business_day('DE', d) AS de_business, is_business_day('US', d) AS us_business
  FROM (VALUES ('2026-12-25'::date), ('2026-12-26'::date), ('2026-12-28'::date)) AS t(d);

\echo == 2. 周起始：2026-12-19（周六）属于哪一周 ==
SELECT 'US' AS region, week_start_of('US','2026-12-19') AS week_start
UNION ALL SELECT 'DE', week_start_of('DE','2026-12-19')
UNION ALL SELECT 'CN', week_start_of('CN','2026-12-19');

\echo == 3. 财年：2026-12-19 与 2026-03-31 落在哪个财年 ==
SELECT 'US' AS region, fiscal_year_of('US','2026-12-19') AS fy_dec
UNION ALL SELECT 'US', fiscal_year_of('US','2026-03-31')
UNION ALL SELECT 'JP', fiscal_year_of('JP','2026-12-19')
UNION ALL SELECT 'JP', fiscal_year_of('JP','2026-03-31')
UNION ALL SELECT 'DE', fiscal_year_of('DE','2026-12-19');

\echo == 4. 月末对齐：1 月 31 日 +1 个月；闰年 ==
SELECT add_months_clamped('2026-01-31',1) AS feb_2026, add_months_clamped('2024-01-31',1) AS feb_2024;

\echo == 5. 失败路径：负工作日、未知地区 ==
SELECT add_business_days('DE','2026-12-23',-1);
SELECT week_start_of('XX','2026-12-19');

\echo == 6. 规则表 ==
SELECT * FROM week_rule ORDER BY region;
SELECT * FROM fiscal_calendar ORDER BY region;
SELECT region, day, name FROM holiday ORDER BY region, day;

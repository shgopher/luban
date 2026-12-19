\echo == 税率版本初始数据（真实税率，日期可查）==
INSERT INTO tax_rate (country, tax_type, category, rate_bps, inclusive, effective_from, effective_to, label) VALUES
 ('DE',    'VAT',   'standard', 1900, true,  '2007-01-01', '2020-06-30', '19%'),
 ('DE',    'VAT',   'standard', 1600, true,  '2020-07-01', '2020-12-31', '16%（2020 临时降税）'),
 ('DE',    'VAT',   'standard', 1900, true,  '2021-01-01', NULL,         '19%'),
 ('FR',    'VAT',   'standard', 2000, true,  '2014-01-01', NULL,         '20%'),
 ('JP',    'GST',   'standard', 800,  true,  '1997-04-01', '2019-09-30', '8%'),
 ('JP',    'GST',   'standard', 1000, true,  '2019-10-01', NULL,         '10%'),
 ('US-CA', 'SALES', 'general',  825,  false, '2019-10-01', NULL,         '8.25%'),
 ('US-OR', 'SALES', 'general',  0,    false, '2019-10-01', NULL,         '0%'),
 ('SG',    'GST',   'standard', 900,  true,  '2024-01-01', NULL,         '9%');
SELECT country, tax_type, rate_bps, inclusive, effective_from, effective_to, label
  FROM tax_rate ORDER BY country, effective_from;

\echo == 1. 含税价倒算：德国 19.99 EUR（2026）==
SELECT * FROM compute_tax('DE', 'standard', 1999, true, '2026-12-19');

\echo == 2. 价外税正算：美国加州 100.00 USD（8.25%）==
SELECT * FROM compute_tax('US-CA', 'general', 10000, false, '2026-12-19');

\echo == 3. 税率版本：日本 2019-10-01 切换 + 德国 2020 临时降税 ==
SELECT v.on_date, c.rate_bps, c.net_cents, c.tax_cents, c.gross_cents, c.rate_version
  FROM (VALUES ('2019-09-30'::date), ('2019-10-01'::date)) v(on_date),
       LATERAL compute_tax('JP', 'standard', 1000, true, v.on_date) c;
SELECT v.on_date, c.rate_bps, c.net_cents, c.tax_cents, c.gross_cents, c.rate_version
  FROM (VALUES ('2020-06-30'::date), ('2020-08-01'::date), ('2021-01-01'::date)) v(on_date),
       LATERAL compute_tax('DE', 'standard', 10000, false, v.on_date) c;

\echo == 4. 分币舍入：3 行 33.33 EUR 的按行舍 vs 合计舍 ==
SELECT (SELECT sum(tax_cents) FROM compute_tax('DE', 'standard', 3333, false, '2026-12-19')) AS sum_line_tax,
       (SELECT tax_cents FROM compute_tax('DE', 'standard', 9999, false, '2026-12-19'))        AS total_tax;

\echo == 5. 开票 + 幂等：德国含税 19.99 ==
SELECT issue_invoice('INV-DE-0001', 'ORD-DE-1', 'DE', 'standard', 'EUR', 1999, true, '2026-12-19', 'Muster GmbH') AS first_call;
SELECT issue_invoice('INV-DE-0001B', 'ORD-DE-1', 'DE', 'standard', 'EUR', 1999, true, '2026-12-19', 'Muster GmbH') AS second_call;
SELECT invoice_id, net_cents, tax_cents, gross_cents, rate_bps, tax_mode, status
  FROM invoice WHERE order_id = 'ORD-DE-1';

\echo == 6. 跨境 B2C（法国 20%）与 B2B reverse charge ==
SELECT issue_invoice('INV-FR-0001', 'ORD-FR-1', 'FR', 'standard', 'EUR', 1999, true, '2026-12-19', 'Société Exemple');
SELECT issue_invoice('INV-FR-0002', 'ORD-FR-2', 'FR', 'standard', 'EUR', 10000, false, '2026-12-19', 'Acme SAS', 'FR12345678901', 'FR', true);
SELECT invoice_id, net_cents, tax_cents, gross_cents, tax_mode, place_of_supply
  FROM invoice WHERE invoice_id IN ('INV-FR-0001', 'INV-FR-0002') ORDER BY invoice_id;

\echo == 7. 失败路径：无税率拒绝 / 缺买方名称 / reverse charge 缺税号 ==
SELECT issue_invoice('INV-XX-0001', 'ORD-XX-1', 'XX', 'standard', 'EUR', 1999, true, '2026-12-19', 'Unknown Ltd');
SELECT issue_invoice('INV-DE-0009', 'ORD-DE-9', 'DE', 'standard', 'EUR', 1999, true, '2026-12-19', '   ');
SELECT issue_invoice('INV-FR-0003', 'ORD-FR-3', 'FR', 'standard', 'EUR', 10000, false, '2026-12-19', 'NoTaxID SAS', NULL, 'FR', true);

\echo == 8. 已开票不可改：UPDATE / DELETE 被触发器拦下 ==
UPDATE invoice SET net_cents = 1 WHERE invoice_id = 'INV-DE-0001';
DELETE FROM invoice WHERE invoice_id = 'INV-DE-0001';

\echo == 9. 红冲重开：生成负数发票；重复红冲被拒；同一订单可重开新票 ==
SELECT red_flush('INV-DE-0001', 'INV-DE-0001-R', '2026-12-20');
SELECT red_flush('INV-DE-0001', 'INV-DE-0001-R2', '2026-12-20');
SELECT issue_invoice('INV-DE-0001-N', 'ORD-DE-1', 'DE', 'standard', 'EUR', 1999, true, '2026-12-21', 'Muster GmbH');
SELECT invoice_id, order_id, net_cents, tax_cents, gross_cents, status, COALESCE(original_invoice_id, '-') AS original
  FROM invoice WHERE order_id = 'ORD-DE-1' ORDER BY invoice_id;

\echo == 10. 税率版本可退：错误的新版本在引用前可撤销；已引用的只能红冲 ==
UPDATE tax_rate SET effective_to = '2026-12-31'
 WHERE country = 'SG' AND effective_from = '2024-01-01';
INSERT INTO tax_rate (country, tax_type, category, rate_bps, inclusive, effective_from, effective_to, label)
VALUES ('SG', 'GST', 'standard', 9999, true, '2027-01-01', NULL, '99%（误录入）');
SELECT '发布后' AS at, rate_bps, label FROM find_tax_rate('SG', 'standard', '2027-06-01');
SELECT revoke_tax_rate(rate_id, true) FROM tax_rate WHERE country = 'SG' AND rate_bps = 9999;
UPDATE tax_rate SET effective_to = NULL
 WHERE country = 'SG' AND effective_from = '2024-01-01';
SELECT '撤销后' AS at, rate_bps, label FROM find_tax_rate('SG', 'standard', '2027-06-01');
SELECT revoke_tax_rate(rate_id, true) FROM tax_rate WHERE country = 'DE' AND label = '19%' AND effective_from = '2021-01-01';

\echo == 11. 区间重叠被拒：试图在 DE 18% 与 19% 之间插一段重叠版本 ==
INSERT INTO tax_rate (country, tax_type, category, rate_bps, inclusive, effective_from, effective_to, label)
VALUES ('DE', 'VAT', 'standard', 1800, true, '2025-01-01', '2027-12-31', '18%（重叠）');

\echo == 12. 影子模式可退：enforce → shadow 后无税率不再拦开票 ==
UPDATE tax_config SET value = 'shadow' WHERE key = 'mode';
SELECT issue_invoice('INV-XX-0002', 'ORD-XX-2', 'XX', 'standard', 'EUR', 1999, true, '2026-12-19', 'Unknown Ltd');
SELECT invoice_id, net_cents, tax_cents, rate_version FROM invoice WHERE order_id = 'ORD-XX-2';
UPDATE tax_config SET value = 'enforce' WHERE key = 'mode';

\echo == 最终发票表 ==
SELECT invoice_id, order_id, net_cents, tax_cents, gross_cents, rate_bps, tax_mode, status, COALESCE(original_invoice_id, '-') AS original
  FROM invoice ORDER BY invoice_id;
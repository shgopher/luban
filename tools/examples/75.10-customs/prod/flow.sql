\echo == 0. 种子：HS 编码 + 归类规则 + SKU 主数据 + 贸易术语 ==
INSERT INTO hs_code VALUES
 ('9617', '真空保温容器（保温杯/壶）', 0.12, 0.13),
 ('7323', '不锈钢厨房或餐桌用器具',   0.18, 0.13),
 ('7013', '玻璃制餐桌/厨房/室内用器皿', 0.20, 0.13),
 ('3924', '塑料制餐桌/厨房用具',       0.08, 0.13);
INSERT INTO hs_rule(material, usage_key, hs_code, priority) VALUES
 ('不锈钢', '真空保温容器', '9617', 1),
 ('不锈钢', '器具',         '7323', 2),
 ('玻璃',   '器皿',         '7013', 1),
 ('塑料',   '餐厨',         '3924', 1);
INSERT INTO sku VALUES
 ('SKU-1001', '保温杯 500ml 304 内胆', '不锈钢', '真空保温容器', 0.350, 0.500, 12.00, '中国', '9617'),
 ('SKU-1002', '玻璃杯 500ml',           '玻璃',   '器皿',         0.450, 0.600,  6.00, '中国', '7013'),
 ('SKU-1003', '塑料运动水壶 600ml',     '塑料',   '餐厨',         0.150, 0.200,  3.00, '中国', '3924');
INSERT INTO trade_term VALUES
 ('FOB', '装运港船上交货',   false, false, false),
 ('CIF', '成本加保险费加运费', true,  true,  false),
 ('DDP', '完税后交货',        true,  true,  true);

\echo == 1. HS 归类：按 材质+用途 取优先级最高的规则 ==
SELECT s.sku_id, s.material AS 材质, s.usage_key AS 用途,
       classify_hs(s.material, s.usage_key) AS 归类结果, s.hs_code AS 主数据HS,
       (classify_hs(s.material, s.usage_key) = s.hs_code) AS 一致
  FROM sku s ORDER BY s.sku_id;
SELECT code, name, duty_rate AS 关税率, vat_rate AS 增值税率 FROM hs_code ORDER BY code;

\echo == 2. 申报要素校验：净重不符被拦、归类不一致被拦（毛重<净重由表 CHECK 拦） ==
INSERT INTO shipment VALUES
 ('EXP-01', 'DDP', 220, 8, 7.10, 'draft'),
 ('EXP-02', 'DDP', 160, 5, 7.10, 'draft'),
 ('EXP-03', 'CIF', 150, 6, 7.10, 'draft'),
 ('EXP-04', 'CIF', 150, 6, 7.10, 'draft'),
 ('EXP-06', 'CIF', 150, 6, 7.10, 'draft');
INSERT INTO shipment_line VALUES
 ('EXP-01', 1, 'SKU-1001', 200, '9617', 70, 100),
 ('EXP-02', 1, 'SKU-1002', 300, '7013', 135, 180),
 ('EXP-03', 1, 'SKU-1001', 200, '9617', 55, 100),
 ('EXP-06', 1, 'SKU-1001', 200, '7323', 70, 100);
DO $$ BEGIN
  INSERT INTO shipment_line VALUES ('EXP-04', 1, 'SKU-1002', 100, '7013', 45, 40);
EXCEPTION WHEN check_violation THEN RAISE NOTICE '被拦截: 毛重不能小于净重（check_violation）'; END $$;
DO $$ BEGIN
  PERFORM declare_shipment('EXP-03');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;
DO $$ BEGIN
  PERFORM declare_shipment('EXP-06');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;

\echo == 3. 正常申报：EXP-01 与 EXP-02（CIF = 货值 + 运费 + 保险；按行分摊算关税与增值税） ==
SELECT 'EXP-01' AS 运单, * FROM declare_shipment('EXP-01');
SELECT 'EXP-02' AS 运单, * FROM declare_shipment('EXP-02');
SELECT shipment_id, cif_usd AS CIF, duty_usd AS 关税, vat_usd AS 增值税, total_usd AS 合计USD, total_cny AS 合计CNY
  FROM declaration ORDER BY shipment_id;

\echo == 4. 反例对照：关掉归类一致性校验（p_strict=false），保温杯手工归 7323，海关照 18% 收 ==
INSERT INTO shipment VALUES ('EXP-01W', 'DDP', 220, 8, 7.10, 'draft');
INSERT INTO shipment_line VALUES ('EXP-01W', 1, 'SKU-1001', 200, '7323', 70, 100);
SELECT 'EXP-01W' AS 运单, * FROM declare_shipment('EXP-01W', false);
SELECT a.shipment_id,
       a.duty_usd AS 错归关税, b.duty_usd AS 正确关税, a.duty_usd - b.duty_usd AS 关税多缴,
       a.total_usd AS 错归合计, b.total_usd AS 正确合计, a.total_usd - b.total_usd AS 合计多缴USD,
       round((a.total_usd - b.total_usd) * 7.10, 2) AS 合计多缴CNY
  FROM declaration a, declaration b
 WHERE a.shipment_id = 'EXP-01W' AND b.shipment_id = 'EXP-01';

\echo == 5. 可退：已申报不能直接改 HS → 作废申报回草稿 → 改 HS → 重新申报 ==
DO $$ BEGIN
  PERFORM amend_hs('EXP-01W', 1, '9617');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;
SELECT cancel_declaration('EXP-01W') AS 作废结果;
SELECT amend_hs('EXP-01W', 1, '9617') AS 更正结果;
SELECT 'EXP-01W-重报' AS 运单, * FROM declare_shipment('EXP-01W');

\echo == 6. 放行：declared → cleared；已清关的运单不能再作废申报 ==
SELECT release_shipment('EXP-01') AS 放行结果;
DO $$ BEGIN
  PERFORM cancel_declaration('EXP-01');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;

\echo == 7. 贸易术语：同一票 EXP-01（已清关），FOB / CIF / DDP 下卖方承担的费用 ==
SELECT term AS 术语, seller_cost_usd AS 卖方承担USD FROM seller_cost('EXP-01');

\echo == 8. 终态：运单状态、申报金额、事件日志 ==
SELECT s.shipment_id, s.term, s.status,
       d.cif_usd AS CIF, d.duty_usd AS 关税, d.vat_usd AS 增值税, d.total_usd AS 合计USD, d.total_cny AS 合计CNY
  FROM shipment s LEFT JOIN declaration d USING (shipment_id)
 ORDER BY s.shipment_id;
SELECT id, shipment_id, status, note FROM shipment_event ORDER BY id;
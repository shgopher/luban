\echo == 1. 初始化：登记品牌安全规则；GD-1 30 天 300 万曝光 / 日目标 10 万 / CPM 20 元 ==
INSERT INTO brand_safety_rule VALUES ('B01', '竞品相邻内容'), ('B02', '负面舆情内容'), ('B03', '违禁品类内容');
INSERT INTO gd_contract VALUES
 ('GD-1', '手机品牌旗舰店', '2026-01-01', '2026-01-30', 3000000, 100000, 2000),
 ('GD-2', '快消客户', '2026-01-01', '2026-01-07', 490000, 70000, 3000);

\echo == 2. GD-1 履约：1-5 天 10 万；6-8 天品牌安全拦截只投 6 万；9-30 天 10 万 ==
SELECT set_delivery('GD-1', d::date, CASE WHEN d::date BETWEEN DATE '2026-01-06' AND DATE '2026-01-08' THEN 60000 ELSE 100000 END,
                    d::date BETWEEN DATE '2026-01-06' AND DATE '2026-01-08',
                    CASE WHEN d::date BETWEEN DATE '2026-01-06' AND DATE '2026-01-08' THEN 'B02' END)
FROM generate_series(timestamp '2026-01-01', timestamp '2026-01-30', interval '1 day') AS d
ORDER BY d;

\echo == 3. 失败路径：越界日、超日目标、未登记品牌安全规则 ==
DO $$ BEGIN
  PERFORM set_delivery('GD-1', '2026-01-31', 100000, false);
EXCEPTION WHEN OTHERS THEN RAISE NOTICE '越界日被拒: %', SQLERRM; END $$;
DO $$ BEGIN
  PERFORM set_delivery('GD-1', '2026-01-02', 120000, false);
EXCEPTION WHEN OTHERS THEN RAISE NOTICE '超日目标被拒: %', SQLERRM; END $$;
DO $$ BEGIN
  PERFORM set_delivery('GD-1', '2026-01-29', 60000, true, 'B99');
EXCEPTION WHEN OTHERS THEN RAISE NOTICE '未登记规则被拒: %', SQLERRM; END $$;

\echo == 4. 缺口核算：已投 2880000，缺口 120000（4.00%）→ 1%-5% 档 ×1.0 → 240000 分 ==
SELECT * FROM calc_gd_shortfall('GD-1');

\echo == 5. 计赔 #1 并验证重复计赔被唯一索引 + 函数拦截 ==
SELECT issue_compensation('GD-1', '品牌安全拦截 3 天导致缺口');
DO $$ BEGIN
  PERFORM issue_compensation('GD-1', '重复提交');
EXCEPTION WHEN OTHERS THEN RAISE NOTICE '重复计赔被拒: %', SQLERRM; END $$;

\echo == 6. 可退：撤销赔付单 #1 改走补量；重复撤销被拒 ==
SELECT void_compensation(1, '客户选择补量');
DO $$ BEGIN
  PERFORM void_compensation(1, '二次撤销');
EXCEPTION WHEN OTHERS THEN RAISE NOTICE '重复撤销被拒: %', SQLERRM; END $$;

\echo == 7. 补量 2 天×10 万后缺口归零，此时计赔返回无需赔付 ==
SELECT grant_makegood('GD-1', '2026-01-31', 100000, '补量第 1 天');
SELECT grant_makegood('GD-1', '2026-02-01', 100000, '补量第 2 天');
SELECT * FROM calc_gd_shortfall('GD-1');
SELECT issue_compensation('GD-1', '补量后复核');

\echo == 8. GD-2 大缺口：7 天每天只投 3.5 万，缺口 50% 走 >5% 档 ×1.5 ==
SELECT set_delivery('GD-2', d::date, 35000, false)
FROM generate_series(date '2026-01-01', date '2026-01-07', interval '1 day') AS d ORDER BY d;
SELECT * FROM calc_gd_shortfall('GD-2');
SELECT issue_compensation('GD-2', '连续低量投放');

\echo == 9. 最终状态 ==
SELECT id, total_target FROM gd_contract ORDER BY id;
SELECT contract_id, sum(delivered) AS delivered, count(*) FILTER (WHERE blocked) AS blocked_days
FROM gd_daily_delivery GROUP BY contract_id ORDER BY contract_id;
SELECT contract_id, sum(impressions) AS makegood FROM gd_makegood GROUP BY contract_id ORDER BY contract_id;
SELECT id, contract_id, shortfall, shortfall_pct, multiplier, amount_cents, state, note FROM gd_compensation ORDER BY id;
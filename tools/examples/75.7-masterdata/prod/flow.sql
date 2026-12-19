\echo == 0. 种子：类目树 + 属性模板 + SPU + SPU 版本快照 ==
INSERT INTO category VALUES ('C-HOME', NULL, '家居用品'), ('C-CUP', 'C-HOME', '保温杯');
INSERT INTO attr_template VALUES
 ('C-CUP', '容量',     true,  'num',  NULL,               200, 2000, 'ml'),
 ('C-CUP', '颜色',     true,  'enum', ARRAY['白','黑','蓝'], NULL, NULL, NULL),
 ('C-CUP', '材质',     true,  'enum', ARRAY['304','316'],   NULL, NULL, NULL),
 ('C-CUP', '保温时长', false, 'num',  NULL,               1,   24,   'h');
INSERT INTO spu(spu_id, name, category_id) VALUES ('SPU-1000', '保温杯', 'C-CUP');
INSERT INTO spu_version(spu_id, version, name, category_id, status)
VALUES ('SPU-1000', 1, '保温杯', 'C-CUP', 'draft');

\echo == 1. 类目属性校验：必填 / 枚举 / 范围 / 单位换算 ==
SELECT create_sku('SKU-1001', 'SPU-1000', '{"容量":"500ml","颜色":"白","材质":"304","保温时长":"12h"}') AS sku1001;
SELECT create_sku('SKU-1002', 'SPU-1000', '{"容量":"0.5L","颜色":"黑","材质":"316"}') AS sku1002;
INSERT INTO sku_naive VALUES ('SKU-1003', 'SPU-1000', '{"颜色":"黑","材质":"316"}');
SELECT sku_id, attrs FROM sku_naive AS 对照_无校验照收;
DO $$ BEGIN
  PERFORM create_sku('SKU-1003', 'SPU-1000', '{"颜色":"黑","材质":"316"}');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;
DO $$ BEGIN
  PERFORM create_sku('SKU-1004', 'SPU-1000', '{"容量":"500ml","颜色":"黑","材质":"201"}');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;
DO $$ BEGIN
  PERFORM create_sku('SKU-1005', 'SPU-1000', '{"容量":"5000ml","颜色":"黑","材质":"304"}');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;
SELECT sku_id, attrs, status FROM sku ORDER BY sku_id;

\echo == 2. 渠道映射：一码一 SKU，一个渠道一个 SKU 只有一个编码 ==
SELECT bind_channel('自营', 'C-NV-001', 'SKU-1001') AS 自营;
SELECT bind_channel('淘宝', 'TB-883001', 'SKU-1001') AS 淘宝;
SELECT bind_channel('京东', 'JD-556201', 'SKU-1001') AS 京东;
DO $$ BEGIN
  PERFORM bind_channel('京东', 'JD-556201', 'SKU-1002');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;
DO $$ BEGIN
  PERFORM bind_channel('京东', 'JD-556202', 'SKU-1001');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;
INSERT INTO channel_mapping_naive VALUES ('京东','JD-556201','SKU-1001'), ('京东','JD-556201','SKU-1002'), ('京东','JD-556202','SKU-1001');
SELECT count(*) AS 对照_无约束照收行数 FROM channel_mapping_naive;
SELECT channel, channel_code, sku_id FROM channel_mapping ORDER BY channel, channel_code;

\echo == 3. 批次与 FEFO 分配（业务日 2026-12-19，SKU-1001 需求 450 件，禁发线 30 天）==
INSERT INTO batch(batch_no, sku_id, produced_on, expiry_on, qty, status, warehouse) VALUES
 ('B2611', 'SKU-1001', '2024-11-30', '2026-11-30',  60, 'active', '上海1号仓'),
 ('B2609', 'SKU-1001', '2025-01-10', '2027-01-10',  80, 'active', '上海1号仓'),
 ('B2612', 'SKU-1001', '2025-01-31', '2027-01-31', 120, 'active', '上海1号仓'),
 ('B2703', 'SKU-1001', '2025-03-31', '2027-03-31', 300, 'active', '上海1号仓'),
 ('B2709', 'SKU-1001', '2025-05-31', '2027-05-31', 200, 'frozen', '上海1号仓'),
 ('B2706', 'SKU-1001', '2025-06-30', '2027-06-30', 200, 'active', '上海1号仓');
INSERT INTO batch_naive SELECT batch_no, sku_id, expiry_on, qty FROM batch;
SELECT 'naive 按到期日排序第一选：' || batch_no || '（到期 ' || expiry_on || '，已过期 ' || (DATE '2026-12-19' - expiry_on) || ' 天）' AS 对照
  FROM batch_naive WHERE sku_id = 'SKU-1001' AND qty > 0 ORDER BY expiry_on LIMIT 1;
SELECT batch_no, allocated, expiry_on, days_left, near_expiry
  FROM fefo_pick('SKU-1001', 450, DATE '2026-12-19', 30);
SELECT batch_no, qty, status FROM batch ORDER BY batch_no;

\echo == 4. 追溯：批次 B2703 去了哪三张订单、召回影响多少 ==
INSERT INTO shipment VALUES
 ('SH-01', 'B2703', 'SO-1771', '杭州客户A',  80, '已签收'),
 ('SH-02', 'B2703', 'SO-1772', '苏州客户B', 100, '已签收'),
 ('SH-03', 'B2703', 'SO-1773', '南京客户C', 120, '在途'),
 ('SH-04', 'B2706', 'SO-1774', '无锡客户D',  50, '在途');
INSERT INTO shipment_naive SELECT * FROM shipment WHERE state = '已签收';
SELECT 'naive 只查已签收：' || count(*) || ' 张订单 ' || sum(qty) || ' 件' AS 对照 FROM shipment_naive WHERE batch_no = 'B2703';
SELECT trace_batch('B2703') AS 首次追溯订单数;
SELECT trace_batch('B2703') AS 重复追溯订单数_幂等;
SELECT batch_no, order_no, customer, qty, state FROM recall_impact ORDER BY order_no;
SELECT '合计 ' || sum(qty) || ' 件：已签收 ' || sum(qty) FILTER (WHERE state = '已签收')
       || ' 件，在途 ' || sum(qty) FILTER (WHERE state = '在途') || ' 件' AS 召回影响面
  FROM recall_impact WHERE batch_no = 'B2703';

\echo == 5. 可退 1：冻结批次后 FEFO 不再选它，解冻恢复 ==
SELECT freeze_batch('B2706') AS 冻结;
DO $$ BEGIN
  PERFORM fefo_pick('SKU-1001', 100, DATE '2026-12-19', 30);
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;
SELECT unfreeze_batch('B2706') AS 解冻;
SELECT batch_no, allocated, days_left, near_expiry FROM fefo_pick('SKU-1001', 100, DATE '2026-12-19', 30);
SELECT batch_no, qty, status FROM batch WHERE batch_no = 'B2706';

\echo == 6. 可退 2：SPU 改错名后按版本快照回滚 ==
UPDATE spu SET name = '保温杯500ml升级款', version = 2 WHERE spu_id = 'SPU-1000';
INSERT INTO spu_version(spu_id, version, name, category_id, status)
SELECT spu_id, version, name, category_id, status FROM spu WHERE spu_id = 'SPU-1000';
SELECT rollback_spu('SPU-1000', 1) AS 回滚;
SELECT spu_id, name, version, status FROM spu WHERE spu_id = 'SPU-1000';
DO $$ BEGIN
  PERFORM rollback_spu('SPU-1000', 9);
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;

\echo == 7. 终态 ==
SELECT sku_id, status FROM sku ORDER BY sku_id;
SELECT count(*) AS 有效渠道映射 FROM channel_mapping WHERE status = 'active';
SELECT count(*) AS 批次行数, sum(qty) AS 在库件数 FROM batch WHERE status = 'active';
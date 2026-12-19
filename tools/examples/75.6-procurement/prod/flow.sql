SET client_min_messages = notice;

\echo == 0. 种子数据：3 家供应商、6 张采购单、6 张 ASN、4 张发票 ==
INSERT INTO supplier (supplier_id, name) VALUES
 ('S-A', '华东包装材料'), ('S-B', '宁波电子元件'), ('S-C', '深圳五金制品');

INSERT INTO delivery_batch (supplier_id, batch_no, qty, on_time, qualified_qty, price_ok)
SELECT 'S-A', 'A' || lpad(g::text, 3, '0'),
       CASE WHEN g <= 2 THEN 3100 ELSE 447 END,
       g > 2,
       CASE WHEN g <= 2 THEN 3100 ELSE 447 END - CASE WHEN g = 5 THEN 256 ELSE 0 END,
       g <= 96
FROM generate_series(1, 100) g;
INSERT INTO delivery_batch (supplier_id, batch_no, qty, on_time, qualified_qty, price_ok)
SELECT 'S-B', 'B' || lpad(g::text, 3, '0'), 300, g <= 34,
       300 - CASE WHEN g = 40 THEN 240 ELSE 0 END, g <= 37
FROM generate_series(1, 40) g;
INSERT INTO delivery_batch (supplier_id, batch_no, qty, on_time, qualified_qty, price_ok)
SELECT 'S-C', 'C' || lpad(g::text, 3, '0'), 200, g <= 12,
       200 - CASE WHEN g = 20 THEN 200 ELSE 0 END, g <= 18
FROM generate_series(1, 20) g;

INSERT INTO po (po_id, supplier_id, status) VALUES
 ('PO-1001', 'S-A', 'confirmed'),
 ('PO-1002', 'S-B', 'confirmed'),
 ('PO-1003', 'S-C', 'confirmed'),
 ('PO-1004', 'S-B', 'confirmed'),
 ('PO-1005', 'S-A', 'confirmed'),
 ('PO-1006', 'S-B', 'confirmed');
INSERT INTO po_line (po_id, line_no, sku, qty, unit_price_cents) VALUES
 ('PO-1001', 1, 'SKU-A', 1200, 1250),
 ('PO-1002', 1, 'SKU-B',  800,  800),
 ('PO-1003', 1, 'SKU-C',  500, 2000),
 ('PO-1004', 1, 'SKU-D',  300,  500),
 ('PO-1005', 1, 'SKU-E',  100, 1000),
 ('PO-1006', 1, 'SKU-F',   50,  400),
 ('PO-1006', 2, 'SKU-F',   20,  400);
INSERT INTO asn (asn_no, po_id) VALUES
 ('ASN-1001', 'PO-1001'), ('ASN-1002', 'PO-1002'), ('ASN-1003', 'PO-1003'),
 ('ASN-1004', 'PO-1004'), ('ASN-1005', 'PO-1005'), ('ASN-1006', 'PO-1006');
INSERT INTO asn_line (asn_no, line_no, qty) VALUES
 ('ASN-1001', 1, 1250), ('ASN-1002', 1, 800), ('ASN-1003', 1, 500),
 ('ASN-1004', 1, 300), ('ASN-1005', 1, 120),
 ('ASN-1006', 1, 50), ('ASN-1006', 2, 20);
INSERT INTO invoice (inv_no, po_id, line_no, qty, unit_price_cents, total_cents) VALUES
 ('INV-1001', 'PO-1001', 1, 1250, 1250, 1562500),
 ('INV-1002', 'PO-1002', 1,  800,  800,  640000),
 ('INV-1003', 'PO-1003', 1,  500, 2050, 1025000),
 ('INV-1004', 'PO-1004', 1,  300,  500,  150000);

\echo == 1. 供应商季度绩效：按批 OTD 与按件 OTD 差在哪 ==
SELECT supplier_id, batches, otd_batch_pct, otd_qty_pct, quality_pct, price_pct, score,
       CASE WHEN score >= 92 THEN '优选' WHEN score >= 85 THEN '合格' ELSE '淘汰观察' END AS grade
  FROM vendor_score ORDER BY score DESC;
UPDATE supplier SET grade = CASE
  WHEN (SELECT score FROM vendor_score v WHERE v.supplier_id = supplier.supplier_id) >= 92 THEN 'preferred'
  WHEN (SELECT score FROM vendor_score v WHERE v.supplier_id = supplier.supplier_id) >= 85 THEN 'qualified'
  ELSE 'probation' END;
SELECT supplier_id, name, grade FROM supplier ORDER BY supplier_id;

\echo == 2. 失败路径 1：没有幂等，同一 ASN 重发两次收货 ==
INSERT INTO gr_naive (asn_no, po_id, line_no, received_qty, qualified_qty) VALUES ('ASN-1001','PO-1001',1,1250,1240);
INSERT INTO gr_naive (asn_no, po_id, line_no, received_qty, qualified_qty) VALUES ('ASN-1001','PO-1001',1,1250,1240);
SELECT count(*) AS 行数, sum(received_qty) AS 实收合计, sum(qualified_qty) AS 合格合计 FROM gr_naive WHERE asn_no='ASN-1001';

\echo == 3. 失败路径 2：超收 1250 件（4.17% > 2% 容差）==
DO $$ BEGIN
  PERFORM receive_goods('GR-1001-X', 'ASN-1001', 1, 1250, 1240);
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;
SELECT '对照：gr_naive 照收 1250 件 → 比采购单多 50 件，多付 ' || to_char(50 * 12.50, 'FM999990.00') || ' 元' AS naive;

\echo -- 生产收货：按容差上限 1224 件收，第一次 received，第二次 duplicate --
SELECT receive_goods('GR-1001-A', 'ASN-1001', 1, 1224, 1224) AS 第一次;
SELECT receive_goods('GR-1001-A-RETRY', 'ASN-1001', 1, 1224, 1224) AS 重试;
SELECT gr_no, received_qty, qualified_qty, status FROM gr WHERE po_id = 'PO-1001';
SELECT po_id, status FROM po WHERE po_id = 'PO-1001';

\echo == 4. 失败路径 3：已关闭的采购单仍能收货吗 ==
SELECT receive_goods('GR-1006-A', 'ASN-1006', 1, 50, 50) AS 先收50件;
SELECT po_id, status FROM po WHERE po_id = 'PO-1006';
SELECT close_po('PO-1006') AS 关闭;
DO $$ BEGIN
  PERFORM receive_goods('GR-1006-B', 'ASN-1006', 2, 20, 20);
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;
SELECT reopen_po('PO-1006') AS 重开;
SELECT receive_goods('GR-1006-B', 'ASN-1006', 2, 20, 20) AS 重开后补收;
SELECT po_id, status FROM po WHERE po_id = 'PO-1006';
SELECT void_gr('GR-1006-B') AS 撤销补收;
SELECT po_id, status FROM po WHERE po_id = 'PO-1006';
SELECT close_po('PO-1006') AS 再次关闭;
SELECT po_id, status FROM po WHERE po_id = 'PO-1006';

\echo == 5. 其余采购单收货（PO-1002/1003 足量、PO-1004 短装 10 件）==
SELECT receive_goods('GR-1002-A', 'ASN-1002', 1, 800, 800) AS 收货;
SELECT receive_goods('GR-1003-A', 'ASN-1003', 1, 500, 500) AS 收货;
SELECT receive_goods('GR-1004-A', 'ASN-1004', 1, 300, 290) AS 收货;

\echo == 6. 失败路径 4：三单匹配只看总金额 ==
SELECT 'PO-1004 发票 1500.00 = 采购单 1500.00 → 只看金额会通过；但合格实收 290 件，多付 ' || to_char(10 * 5.00, 'FM9990.00') || ' 元' AS naive;

\echo == 7. 生产版三单匹配 ==
SELECT match_invoice('INV-1001');
SELECT match_invoice('INV-1002');
SELECT match_invoice('INV-1003');
SELECT match_invoice('INV-1004');
SELECT m.inv_no, i.po_id,
       to_char(i.total_cents / 100.0, 'FM999990.00')   AS 发票金额,
       to_char(m.payable_cents / 100.0, 'FM999990.00') AS 应付金额,
       to_char(m.diff_cents / 100.0, 'FM999990.00')    AS 差异金额,
       m.status, m.reason
  FROM match_result m JOIN invoice i USING (inv_no) ORDER BY m.inv_no;

\echo == 8. 本期对账汇总 ==
SELECT to_char(sum(i.total_cents) / 100.0, 'FM999990.00')   AS 发票合计,
       to_char(sum(m.payable_cents) / 100.0, 'FM999990.00') AS 应付合计,
       to_char(sum(m.diff_cents) / 100.0, 'FM999990.00')    AS 挂起差异
  FROM invoice i JOIN match_result m USING (inv_no);

\echo == 9. 可退：已匹配的采购单不许直接撤收货 ==
DO $$ BEGIN
  PERFORM void_gr('GR-1002-A');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;

\echo == 10. 可退：receive_guard 切到 shadow，超收不再拦、只记 NOTICE ==
UPDATE procurement_config SET value = 'shadow' WHERE key = 'receive_guard';
SELECT receive_goods('GR-1005-A', 'ASN-1005', 1, 120, 120) AS 影子模式收货;
SELECT po_id, status FROM po WHERE po_id = 'PO-1005';
UPDATE procurement_config SET value = 'enforce' WHERE key = 'receive_guard';
SELECT void_gr('GR-1005-A') AS 撤销影子收货;
SELECT po_id, status FROM po WHERE po_id = 'PO-1005';

\echo == 11. 主表最终状态 ==
SELECT po_id, status FROM po ORDER BY po_id;
SELECT count(*) AS 有效收货单 FROM gr WHERE status = 'active';
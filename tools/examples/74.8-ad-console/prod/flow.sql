\echo == 1. 初始化：A1 日预算 1000 万分（10 万元），camp1 500 万 + camp2 400 万 ==
INSERT INTO advertiser VALUES ('A1', '手机品牌旗舰店', 10000000), ('A2', '第三方代理商客户', 5000000);
INSERT INTO campaign (id, advertiser_id, name, daily_budget_cents) VALUES
 ('camp1', 'A1', '换季拉新', 5000000),
 ('camp2', 'A1', '周末促活', 4000000);
INSERT INTO ad_group (id, campaign_id, name, daily_budget_cents, bid_cents, max_bid_cents) VALUES
 ('g1', 'camp1', '核心词', 3000000, 200, 500),
 ('g2', 'camp1', '长尾词', 1500000, 300, 500),
 ('g3', 'camp2', '周末高意图', 4000000, 480, 500);
INSERT INTO operator VALUES ('owner_u', 'owner'), ('op_u', 'operator'), ('viewer_v', 'viewer'), ('agency_x', 'agency');
INSERT INTO agency_binding (agency_id, advertiser_id, can_write) VALUES ('agency_x', 'A2', true);

\echo == 2. 失败路径一：新建 camp3 日预算 200 万，账户合计 1100 万 > 1000 万被触发器拦下 ==
DO $$ BEGIN
  INSERT INTO campaign (id, advertiser_id, name, daily_budget_cents) VALUES ('camp3', 'A1', '超预算计划', 2000000);
EXCEPTION WHEN OTHERS THEN
  RAISE NOTICE '层级预算被拒: %', SQLERRM;
END $$;
DO $$ BEGIN
  INSERT INTO ad_group (id, campaign_id, name, daily_budget_cents, bid_cents, max_bid_cents) VALUES ('g4', 'camp1', '超预算单元', 2500000, 100, 500);
EXCEPTION WHEN OTHERS THEN
  RAISE NOTICE '单元预算被拒: %', SQLERRM;
END $$;

\echo == 3. 批量提价 10%（批次 B-9001）：g1/g2 成功，g3 480→528 超过上限 500 失败 ==
SELECT * FROM batch_raise_bid('op_u', 'B-9001', ARRAY['g1','g2','g3'], 10);

\echo == 4. 同一批次 B-9001 重放：成功过的 g1/g2 幂等跳过，g3 仍失败 ==
SELECT * FROM batch_raise_bid('op_u', 'B-9001', ARRAY['g1','g2','g3'], 10);

\echo == 5. 乐观锁：两位操作人都基于 v2 改 g1，第一位成功，第二位版本冲突 ==
SELECT update_bid('op_u', 'g1', 250, 2);
DO $$ BEGIN
  PERFORM update_bid('owner_u', 'g1', 240, 2);
EXCEPTION WHEN OTHERS THEN
  RAISE NOTICE '第二位被拒: %', SQLERRM;
END $$;

\echo == 6. 权限：代理商 agency_x 未绑定 A1 被拒；viewer_v 只读被拒 ==
DO $$ BEGIN
  PERFORM update_bid('agency_x', 'g2', 320, 2);
EXCEPTION WHEN OTHERS THEN
  RAISE NOTICE '代理商被拒: %', SQLERRM;
END $$;
DO $$ BEGIN
  PERFORM update_bid('viewer_v', 'g2', 320, 2);
EXCEPTION WHEN OTHERS THEN
  RAISE NOTICE '只读被拒: %', SQLERRM;
END $$;

\echo == 7. 预算变更审批：camp2 400 万 → 500 万（+25% > 20%）申请 REQ-1 ==
SELECT request_budget_change('op_u', 'camp2', 5000000);
DO $$ BEGIN
  PERFORM decide_budget(1, 'op_u', true);
EXCEPTION WHEN OTHERS THEN
  RAISE NOTICE '非 owner 审批被拒: %', SQLERRM;
END $$;
SELECT decide_budget(1, 'owner_u', true);
SELECT id, daily_budget_cents, version FROM campaign WHERE id = 'camp2';

\echo == 8. 失败路径二：再申请 camp2 → 650 万（+30%），owner 同意时撞层级约束 1100 万 > 1000 万被拒 ==
SELECT request_budget_change('op_u', 'camp2', 6500000);
DO $$ BEGIN
  PERFORM decide_budget(2, 'owner_u', true);
EXCEPTION WHEN OTHERS THEN
  RAISE NOTICE '审批通过时撞层级约束被拒: %', SQLERRM;
END $$;
SELECT id, state FROM approval_request WHERE id = 2;

\echo == 9. 驳回路径：再申请 camp2 → 620 万（+24%），owner 驳回，预算不变 ==
SELECT request_budget_change('op_u', 'camp2', 6200000);
SELECT decide_budget(3, 'owner_u', false);
SELECT id, daily_budget_cents FROM campaign WHERE id = 'camp2';

\echo == 10. 可退：回滚 B-9001 对 g1 的提价，第二次回滚同一条被拒 ==
SELECT revert_change((SELECT id FROM change_log WHERE batch_id = 'B-9001' AND entity_id = 'g1'), 'owner_u');
DO $$ BEGIN
  PERFORM revert_change((SELECT id FROM change_log WHERE batch_id = 'B-9001' AND entity_id = 'g1'), 'owner_u');
EXCEPTION WHEN OTHERS THEN
  RAISE NOTICE '重复回滚被拒: %', SQLERRM;
END $$;

\echo == 11. 最终状态 ==
SELECT id, daily_budget_cents, version FROM campaign ORDER BY id;
SELECT id, bid_cents, version FROM ad_group ORDER BY id;
SELECT id, campaign_id, state, approver FROM approval_request ORDER BY id;
SELECT id, entity, entity_id, batch_id, old_val, new_val, actor, reverted FROM change_log ORDER BY id;
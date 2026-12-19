\echo == 1. 建两个广告主和创意草稿 ==
INSERT INTO creative (id, advertiser_id, name) VALUES
 ('C-1001', 'adv1', '手机换季活动'),
 ('C-1002', 'adv1', '医疗服务咨询');
INSERT INTO qualification VALUES ('adv1', 'medical', 'MED-2026-001');

\echo == 2. C-1001 v1：机审通过 → 人工通过 → active=v1 ==
SELECT submit_version('C-1001', 'image', 1200, 628, 2048, 0, '换季清仓 限时 8 折', 'shop.example.com', 'general', 'a1f3c9e2');
SELECT machine_audit('C-1001', 1);
SELECT manual_audit('C-1001', 1, true, 'reviewer-1');
SELECT id, active_version, state FROM creative WHERE id = 'C-1001';

\echo == 3. 失败路径一：改已通过 v1 的文案被触发器拦下（必须提交新版本）==
DO $$ BEGIN
  UPDATE creative_version SET copy_text = '偷偷改文案' WHERE creative_id = 'C-1001' AND version = 1;
EXCEPTION WHEN OTHERS THEN
  RAISE NOTICE '不可改被拒: %', SQLERRM;
END $$;

\echo == 4. C-1001 v2：文案「全网最好用的手机」机审驳回，线上仍是 v1 ==
SELECT submit_version('C-1001', 'image', 1200, 628, 2048, 0, '全网最好用的手机', 'shop.example.com', 'general', 'c3d4e5f6');
SELECT machine_audit('C-1001', 2);
SELECT version, state, reason FROM creative_version WHERE creative_id = 'C-1001' ORDER BY version;
SELECT active_version FROM creative WHERE id = 'C-1001';

\echo == 5. 失败路径二：对已驳回的 v2 做人工审核被拒 ==
DO $$ BEGIN
  PERFORM manual_audit('C-1001', 2, true, 'reviewer-1');
EXCEPTION WHEN OTHERS THEN
  RAISE NOTICE '非法状态迁移被拒: %', SQLERRM;
END $$;

\echo == 6. C-1001 v3：新素材机审通过 → 人工通过 → active=v3，v1 变 superseded ==
SELECT submit_version('C-1001', 'image', 1080, 1080, 1024, 0, '周末上新 满 200 减 30', 'www.example.com', 'general', 'b2c7a9d1');
SELECT machine_audit('C-1001', 3);
SELECT manual_audit('C-1001', 3, true, 'reviewer-1');
SELECT version, state FROM creative_version WHERE creative_id = 'C-1001' ORDER BY version;
SELECT id, active_version, state FROM creative WHERE id = 'C-1001';

\echo == 7. 失败路径三：C-1002 复用 C-1001 v1 素材指纹 → 重复被拒 ==
DO $$ BEGIN
  PERFORM submit_version('C-1002', 'image', 1200, 628, 2048, 0, '换季清仓 限时 8 折', 'shop.example.com', 'general', 'a1f3c9e2');
EXCEPTION WHEN OTHERS THEN
  RAISE NOTICE '素材重复被拒: %', SQLERRM;
END $$;

\echo == 8. 失败路径四：C-1002 医疗行业先无资质被机审驳回；补资质后同一素材重提通过 ==
DELETE FROM qualification WHERE advertiser_id = 'adv1' AND category = 'medical';
SELECT submit_version('C-1002', 'image', 750, 400, 800, 0, '正规医疗咨询', 'shop.example.com', 'medical', 'd4e5f6a7');
SELECT machine_audit('C-1002', 1);
SELECT version, state, reason FROM creative_version WHERE creative_id = 'C-1002' ORDER BY version;
INSERT INTO qualification VALUES ('adv1', 'medical', 'MED-2026-001');
SELECT submit_version('C-1002', 'image', 750, 400, 800, 0, '正规医疗咨询', 'shop.example.com', 'medical', 'd4e5f6a7');
SELECT machine_audit('C-1002', 2);
SELECT manual_audit('C-1002', 2, true, 'reviewer-2');

\echo == 9. 回滚与可退：C-1001 回滚到 v1 成功；回滚到已驳回的 v2 被拒 ==
SELECT rollback_creative('C-1001', 1);
DO $$ BEGIN
  PERFORM rollback_creative('C-1001', 2);
EXCEPTION WHEN OTHERS THEN
  RAISE NOTICE '回滚到驳回版本被拒: %', SQLERRM;
END $$;
SELECT active_version, state FROM creative WHERE id = 'C-1001';

\echo == 10. 线上违规处置：暂停 → 申诉恢复 ==
SELECT set_creative_state('C-1001', 'paused', '落地页违规');
SELECT set_creative_state('C-1001', 'running', '申诉复核通过');

\echo == 11. 最终版本表与审核流水条数 ==
SELECT creative_id, version, state, reason FROM creative_version ORDER BY creative_id, version;
SELECT creative_id, version, action, actor, detail FROM audit_log ORDER BY id;
SELECT count(*) AS audit_rows FROM audit_log;
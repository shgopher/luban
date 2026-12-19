\echo == 1. 默认策略：enforce，密度上限 25%，normal>=0.70，throttle>=0.60，连续 3 天低分暂停，负反馈>5% 暂停 ==
SELECT mode, max_density_pct, q_normal, q_throttle, low_days_limit, neg_pause_pct FROM feed_policy;

\echo == 2. 密度检查：10 条内容请求 3 条广告（30% > 25%，上限 2 条）==
SELECT * FROM check_density(10, 3);

\echo == 3. 开关可退：shadow 只记录不丢、off 不检查、未知模式被拒 ==
SELECT set_policy_mode('shadow');
SELECT * FROM check_density(10, 3);
SELECT set_policy_mode('off');
SELECT * FROM check_density(10, 3);
DO $$ BEGIN
  PERFORM set_policy_mode('bogus');
EXCEPTION WHEN OTHERS THEN RAISE NOTICE '未知模式被拒: %', SQLERRM; END $$;
SELECT set_policy_mode('enforce');

\echo == 4. 第 1 天质量核算：ad1 正常、ad2 低分限流、ad3 质量 0.90 但负反馈 6% 一票暂停 ==
SELECT recompute_quality('ad1', '2026-12-01', 0.80, 0.80, 0.80, 1.0);
SELECT recompute_quality('ad2', '2026-12-01', 0.45, 0.65, 0.65, 2.0);
SELECT recompute_quality('ad3', '2026-12-01', 0.90, 0.90, 0.90, 6.0);

\echo == 5. 连续低分：ad2 第 2 天仍 0.57，第 3 天触发连续 3 天低分暂停 ==
SELECT recompute_quality('ad2', '2026-12-02', 0.45, 0.65, 0.65, 2.0);
SELECT recompute_quality('ad2', '2026-12-03', 0.45, 0.65, 0.65, 2.0);

\echo == 6. 整改恢复：ad2 改善到 0.73、ad3 负反馈降到 2.1% 且 Q=0.88，均恢复 normal ==
SELECT recompute_quality('ad2', '2026-12-04', 0.70, 0.80, 0.70,2.0);
SELECT recompute_quality('ad3', '2026-12-04', 0.88, 0.88, 0.88, 2.1);

\echo == 7. 最终状态 ==
SELECT ad_id, status, low_days, quality, reason, updated_day FROM ad_quality_state ORDER BY ad_id;
SELECT ad_id, day, ctr_ratio, lp_score, relevance, neg_rate_pct, quality, state FROM ad_quality_daily ORDER BY ad_id, day;
SELECT * FROM check_density(20, 5);
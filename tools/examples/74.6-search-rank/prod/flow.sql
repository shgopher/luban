\echo == 1. 建数据：10 条广告（ad8 下架）+ 5000 条填充广告，共 5010 条 ==
INSERT INTO ad VALUES
 ('ad1',  ARRAY['手机','数码'], 'A1', 'CPC',   80, 300,    0, ARRAY[0.9,0.2,0.1]::real[], 1),
 ('ad2',  ARRAY['手机','学生'], 'A1', 'CPC',   60, 200,    0, ARRAY[0.8,0.3,0.1]::real[], 1),
 ('ad3',  ARRAY['数码','配件'], 'A2', 'CPM', 1200, 100,    0, ARRAY[0.4,0.8,0.1]::real[], 1),
 ('ad4',  ARRAY['手机','游戏'], 'A2', 'CPA', 3000, 250,  500, ARRAY[0.7,0.1,0.3]::real[], 1),
 ('ad5',  ARRAY['学生','文具'], 'A1', 'CPC',   50, 150,    0, ARRAY[0.2,0.9,0.2]::real[], 1),
 ('ad6',  ARRAY['耳机','数码'], 'A3', 'CPC',   70, 220,    0, ARRAY[0.5,0.5,0.5]::real[], 1),
 ('ad7',  ARRAY['手机','耳机'], 'A3', 'CPM', 1000, 120,    0, ARRAY[0.6,0.2,0.6]::real[], 1),
 ('ad8',  ARRAY['手机','促销'], 'A2', 'CPC',   90,  80,    0, ARRAY[0.3,0.3,0.8]::real[], 0),
 ('ad9',  ARRAY['数码','平板'], 'A4', 'CPC',   65, 180,    0, ARRAY[0.7,0.4,0.2]::real[], 1),
 ('ad10', ARRAY['学生','课程'], 'A4', 'CPA', 2500, 300,  400, ARRAY[0.2,0.8,0.3]::real[], 1);
INSERT INTO ad
  SELECT 'f' || lpad(i::text, 4, '0'), ARRAY['filler_' || i], 'F', 'CPC', 50, 100, 0,
         ARRAY[0.1,0.1,0.1]::real[], 1
  FROM generate_series(1, 5000) AS i;

INSERT INTO rank_model VALUES
 ('v1', -7.0, 1.2, 0.6, 30.0, true),
 ('v2', -6.0, 1.2, 0.6, 30.0, false);

\echo == 2. 倒排索引：terms && ARRAY['手机','数码'] 走 GIN 索引（5010 行里只取 8 行）==
-- 5010 行的小表优化器嫌索引贵会直接 Seq Scan；这里关掉 seqscan 强制展示 GIN 访问路径
SET enable_seqscan = off;
EXPLAIN (ANALYZE, COSTS OFF, TIMING OFF, SUMMARY OFF)
SELECT ad_id FROM ad
 WHERE terms && ARRAY['手机','数码']::text[]
 ORDER BY ad_id;
RESET enable_seqscan;

\echo == 3. 三路召回并集（关键词 + 人群 A1 + 向量 Top2）= 8 条 ==
WITH kw AS (SELECT ad_id FROM ad WHERE status = 1 AND terms && ARRAY['手机','数码']::text[]),
     aud AS (SELECT ad_id FROM ad WHERE status = 1 AND audience = 'A1'),
     vec AS (SELECT ad_id FROM ad WHERE status = 1
             ORDER BY cosine(vec, ARRAY[0.9,0.2,0.1]::real[]) DESC, ad_id LIMIT 2),
     u AS (SELECT ad_id FROM kw UNION SELECT ad_id FROM aud UNION SELECT ad_id FROM vec)
SELECT count(*) AS candidates, string_agg(ad_id, ',' ORDER BY ad_id) AS ids FROM u;
SELECT count(*) AS kw_hits FROM ad WHERE status = 1 AND terms && ARRAY['手机','数码']::text[];
SELECT count(*) AS aud_hits FROM ad WHERE status = 1 AND audience = 'A1';
SELECT ad_id, round(cosine(vec, ARRAY[0.9,0.2,0.1]::real[])::numeric, 3) AS cos
  FROM ad WHERE status = 1 ORDER BY cos DESC, ad_id LIMIT 2;

\echo == 4. 粗排前 4（2*词命中 + 1*人群 + 20*历史CTR）==
SELECT ad_id, score FROM coarse_top(ARRAY['手机','数码'], 'A1', 4);

\echo == 5. 精排：粗排 Top4 的 pCTR 与 eCPM ==
SELECT * FROM fine_rank(ARRAY['手机','数码'], 'A1');

\echo == 6. 粗排截断检查：把 8 条候选全部精排，ad3 本来排第 2（CPM 12 元）却被粗排截掉 ==
WITH kw AS (SELECT ad_id FROM ad WHERE status = 1 AND terms && ARRAY['手机','数码']::text[]),
     aud AS (SELECT ad_id FROM ad WHERE status = 1 AND audience = 'A1'),
     vec AS (SELECT ad_id FROM ad WHERE status = 1
             ORDER BY cosine(vec, ARRAY[0.9,0.2,0.1]::real[]) DESC, ad_id LIMIT 2),
     u AS (SELECT ad_id FROM kw UNION SELECT ad_id FROM aud UNION SELECT ad_id FROM vec)
SELECT * FROM fine_rank_from((SELECT array_agg(ad_id ORDER BY ad_id) FROM u), ARRAY['手机','数码'], 'A1');

\echo == 7. 失败路径一：召回忘写 status=1，已下架的 ad8 被放进来（候选 8 → 9）==
WITH kw AS (SELECT ad_id FROM ad WHERE terms && ARRAY['手机','数码']::text[]),
     aud AS (SELECT ad_id FROM ad WHERE audience = 'A1'),
     vec AS (SELECT ad_id FROM ad WHERE status = 1
             ORDER BY cosine(vec, ARRAY[0.9,0.2,0.1]::real[]) DESC, ad_id LIMIT 2),
     u AS (SELECT ad_id FROM kw UNION SELECT ad_id FROM aud UNION SELECT ad_id FROM vec)
SELECT count(*) AS candidates_without_status, bool_or(ad_id = 'ad8') AS has_offline FROM u;

\echo == 8. 失败路径二：没有 GIN 索引，查询退化为 Seq Scan（扫 5010 行只为找 8 行）==
DROP INDEX ad_terms_gin;
EXPLAIN (ANALYZE, COSTS OFF, TIMING OFF, SUMMARY OFF)
SELECT ad_id FROM ad
 WHERE terms && ARRAY['手机','数码']::text[]
 ORDER BY ad_id;
CREATE INDEX ad_terms_gin ON ad USING GIN (terms);

\echo == 9. 失败路径三与可退：切换到校准错误的 v2 → pCTR 翻倍 → 回滚 v1；未知版本被拒 ==
SELECT set_model('v2') AS active_model;
SELECT * FROM fine_rank(ARRAY['手机','数码'], 'A1');
SELECT set_model('v1') AS rolled_back_model;
SELECT * FROM fine_rank(ARRAY['手机','数码'], 'A1') WHERE ad_id = 'ad1';
DO $$ BEGIN
  PERFORM set_model('v9');
EXCEPTION WHEN OTHERS THEN
  RAISE NOTICE '未知模型版本被拒: %', SQLERRM;
END $$;

\echo == 10. 最终确认：只有一个 active 模型，在线广告 5009 条 ==
SELECT version, active FROM rank_model ORDER BY version;
SELECT status, count(*) FROM ad GROUP BY status ORDER BY status;
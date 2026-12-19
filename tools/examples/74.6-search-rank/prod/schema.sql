SET client_min_messages = warning;

-- 74.6 广告检索与排序 · 生产版（PostgreSQL 16.16）
-- 表：ad（广告与特征）、rank_model（pCTR 模型版本，只能有一个 active）、rank_config（开关）。
DROP TABLE IF EXISTS ad CASCADE;
DROP TABLE IF EXISTS rank_model CASCADE;
DROP TABLE IF EXISTS rank_config CASCADE;

CREATE TABLE ad (
  ad_id        text PRIMARY KEY,
  terms        text[] NOT NULL,
  audience     text NOT NULL,
  bid_type     text NOT NULL CHECK (bid_type IN ('CPC', 'CPM', 'CPA')),
  bid_cents    int NOT NULL CHECK (bid_cents > 0),
  hist_ctr_bps int NOT NULL CHECK (hist_ctr_bps BETWEEN 0 AND 10000),
  p_cvr_bps    int NOT NULL DEFAULT 0,
  vec          real[] NOT NULL,
  status       smallint NOT NULL CHECK (status IN (0, 1))  -- 1 在线 0 下架
);

-- 倒排索引：数组列上的 GIN 索引，terms && ARRAY[...] 走 Bitmap Index Scan
CREATE INDEX ad_terms_gin ON ad USING GIN (terms);
CREATE INDEX ad_aud_online ON ad (audience) WHERE status = 1;

CREATE TABLE rank_model (
  version text PRIMARY KEY,
  w0      real NOT NULL,
  w1      real NOT NULL,
  w2      real NOT NULL,
  w3      real NOT NULL,
  active  boolean NOT NULL DEFAULT false
);
CREATE UNIQUE INDEX rank_model_one_active ON rank_model (active) WHERE active;

CREATE TABLE rank_config (
  key   text PRIMARY KEY,
  value text NOT NULL
);
INSERT INTO rank_config VALUES ('enforce', 'on');  -- 可退开关：off 时只记影子分不换排序

-- 余弦相似度：向量召回用
CREATE OR REPLACE FUNCTION cosine(a real[], b real[]) RETURNS real AS $$
  SELECT CASE WHEN na = 0 OR nb = 0 THEN 0
              ELSE (SELECT sum(a[i] * b[i]) FROM generate_subscripts(a, 1) AS i) / (sqrt(na) * sqrt(nb)) END
  FROM (SELECT sum(x * x) AS na FROM unnest(a) AS x) s1,
       (SELECT sum(y * y) AS nb FROM unnest(b) AS y) s2;
$$ LANGUAGE sql IMMUTABLE;

-- 粗排：score = 2*词命中数 + 1*人群命中 + 20*历史CTR，取前 k
CREATE OR REPLACE FUNCTION coarse_top(user_terms text[], user_aud text, k int)
RETURNS TABLE(ad_id text, score numeric) AS $$
  WITH c AS (
    SELECT a.ad_id,
           (SELECT count(*) FROM unnest(user_terms) ut WHERE ut = ANY (a.terms)) AS match_cnt,
           CASE WHEN a.audience = user_aud THEN 1 ELSE 0 END AS aud_hit,
           a.hist_ctr_bps::numeric / 10000.0 AS ctr
    FROM ad a
    WHERE a.status = 1 AND (a.terms && user_terms OR a.audience = user_aud)
  )
  SELECT ad_id, round(2 * match_cnt + aud_hit + 20 * ctr, 2) AS score
  FROM c ORDER BY score DESC, ad_id LIMIT k;
$$ LANGUAGE sql STABLE;

-- 精排：pCTR = sigmoid(w0 + w1*词命中 + w2*人群命中 + w3*历史CTR)，再按计费方式折 eCPM
CREATE OR REPLACE FUNCTION fine_rank_from(cand text[], user_terms text[], user_aud text)
RETURNS TABLE(ad_id text, pctr numeric, ecpm numeric) AS $$
  WITH m AS (SELECT * FROM rank_model WHERE active),
  c AS (
    SELECT a.ad_id, a.bid_type, a.bid_cents, a.p_cvr_bps,
           (SELECT count(*) FROM unnest(user_terms) ut WHERE ut = ANY (a.terms))::numeric AS match_cnt,
           CASE WHEN a.audience = user_aud THEN 1::numeric ELSE 0::numeric END AS aud_hit,
           a.hist_ctr_bps::numeric / 10000.0 AS ctr,
           m.w0::numeric AS w0, m.w1::numeric AS w1, m.w2::numeric AS w2, m.w3::numeric AS w3
    FROM ad a CROSS JOIN m
    WHERE a.ad_id = ANY (cand)
  ),
  p AS (
    SELECT ad_id, bid_type, bid_cents, p_cvr_bps,
           (1.0 / (1.0 + exp(-(w0 + w1 * match_cnt + w2 * aud_hit + w3 * ctr))))::numeric AS p
    FROM c
  )
  SELECT ad_id,
         round(p, 4) AS pctr,
         round(CASE bid_type
                 WHEN 'CPM' THEN bid_cents::numeric / 100
                 WHEN 'CPC' THEN (bid_cents::numeric / 100) * p * 1000
                 WHEN 'CPA' THEN (bid_cents::numeric / 100) * p * (p_cvr_bps::numeric / 10000.0) * 1000
               END, 2) AS ecpm
  FROM p ORDER BY 3 DESC, 1;
$$ LANGUAGE sql STABLE;

CREATE OR REPLACE FUNCTION fine_rank(user_terms text[], user_aud text)
RETURNS TABLE(ad_id text, pctr numeric, ecpm numeric) AS $$
  SELECT f.ad_id, f.pctr, f.ecpm
  FROM fine_rank_from((SELECT array_agg(ad_id) FROM coarse_top(user_terms, user_aud, 4)), user_terms, user_aud) f;
$$ LANGUAGE sql STABLE;

-- 模型切换：整表先关再开，避免瞬时两个 active 撞唯一索引；版本不存在直接报错
CREATE OR REPLACE FUNCTION set_model(v text) RETURNS text AS $$
DECLARE cnt int;
BEGIN
  SELECT count(*) INTO cnt FROM rank_model WHERE version = v;
  IF cnt = 0 THEN
    RAISE EXCEPTION '模型版本不存在: %', v;
  END IF;
  UPDATE rank_model SET active = false;
  UPDATE rank_model SET active = true WHERE version = v;
  RETURN v;
END $$ LANGUAGE plpgsql;
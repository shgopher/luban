SET client_min_messages = warning;

-- 74.5 增补 · 广告质量与用户体验 · 生产版（PostgreSQL 16.16）
-- 表：feed_policy（密度与质量阈值开关）、ad_quality_daily（每日质量数据）、
--     ad_quality_state（广告当前质量状态）。
DROP TABLE IF EXISTS ad_quality_daily CASCADE;
DROP TABLE IF EXISTS ad_quality_state CASCADE;
DROP TABLE IF EXISTS feed_policy CASCADE;

CREATE TABLE feed_policy (
  id int PRIMARY KEY CHECK (id = 1),
  mode text NOT NULL DEFAULT 'enforce' CHECK (mode IN ('enforce', 'shadow', 'off')),
  max_density_pct int NOT NULL DEFAULT 25 CHECK (max_density_pct BETWEEN 0 AND 100),
  q_normal numeric(4,2) NOT NULL DEFAULT 0.70,
  q_throttle numeric(4,2) NOT NULL DEFAULT 0.60,
  low_days_limit int NOT NULL DEFAULT 3 CHECK (low_days_limit >= 1),
  neg_pause_pct numeric(4,1) NOT NULL DEFAULT 5.0
);
INSERT INTO feed_policy (id) VALUES (1);

CREATE TABLE ad_quality_daily (
  ad_id text NOT NULL,
  day date NOT NULL,
  ctr_ratio numeric(4,2) NOT NULL CHECK (ctr_ratio BETWEEN 0 AND 2),
  lp_score numeric(4,2) NOT NULL CHECK (lp_score BETWEEN 0 AND 1),
  relevance numeric(4,2) NOT NULL CHECK (relevance BETWEEN 0 AND 1),
  neg_rate_pct numeric(5,2) NOT NULL CHECK (neg_rate_pct >= 0),
  quality numeric(4,2) NOT NULL,
  state text NOT NULL,
  PRIMARY KEY (ad_id, day)
);

CREATE TABLE ad_quality_state (
  ad_id text PRIMARY KEY,
  status text NOT NULL CHECK (status IN ('normal', 'throttled', 'paused')),
  low_days int NOT NULL DEFAULT 0,
  quality numeric(4,2) NOT NULL DEFAULT 0,
  reason text NOT NULL DEFAULT '',
  updated_day date
);

CREATE OR REPLACE FUNCTION set_policy_mode(p_mode text) RETURNS text AS $$
BEGIN
  IF p_mode NOT IN ('enforce', 'shadow', 'off') THEN
    RAISE EXCEPTION '未知策略模式: %（只允许 enforce/shadow/off）', p_mode;
  END IF;
  UPDATE feed_policy SET mode = p_mode WHERE id = 1;
  RETURN format('policy mode=%s', p_mode);
END $$ LANGUAGE plpgsql;

-- 密度检查：enforce 丢弃超限部分；shadow 放行但给出 would_drop；off 不检查
CREATE OR REPLACE FUNCTION check_density(p_feed_items int, p_ad_count int)
RETURNS TABLE(allowed int, dropped int, action text) AS $$
DECLARE p feed_policy%ROWTYPE; density_pct int; max_allowed int; would_drop int;
BEGIN
  SELECT * INTO p FROM feed_policy WHERE id = 1;
  IF p_feed_items <= 0 OR p_ad_count < 0 THEN RAISE EXCEPTION '密度检查参数非法: items=%, ads=%', p_feed_items, p_ad_count; END IF;
  density_pct := p_ad_count * 100 / p_feed_items;
  max_allowed := p_feed_items * p.max_density_pct / 100;
  IF p.mode = 'off' THEN
    allowed := p_ad_count; dropped := 0;
    action := format('off:不检查，放行 %s 条', p_ad_count);
  ELSIF p.mode = 'shadow' THEN
    would_drop := GREATEST(p_ad_count - max_allowed, 0);
    allowed := p_ad_count; dropped := 0;
    action := format('shadow:放行 %s 条，本应丢弃 %s 条（密度 %s%% > %s%%，上限 %s 条）',
                     p_ad_count, would_drop, density_pct, p.max_density_pct, max_allowed);
  ELSE
    allowed := LEAST(p_ad_count, max_allowed);
    dropped := p_ad_count - allowed;
    IF dropped = 0 THEN
      action := format('enforce:密度 %s%% ≤ %s%%，放行 %s 条', density_pct, p.max_density_pct, p_ad_count);
    ELSE
      action := format('enforce:丢弃 %s 条（密度 %s%% > %s%%，上限 %s 条）',
                       dropped, density_pct, p.max_density_pct, max_allowed);
    END IF;
  END IF;
  RETURN NEXT;
END $$ LANGUAGE plpgsql;

-- 质量核算：Q=0.4*CTR比值 + 0.3*落地页体验 + 0.3*相关性；负反馈超阈一票暂停
CREATE OR REPLACE FUNCTION recompute_quality(p_ad text, p_day date, p_ctr numeric, p_lp numeric, p_rel numeric, p_neg numeric)
RETURNS text AS $$
DECLARE p feed_policy%ROWTYPE; q numeric(4,2); s ad_quality_state%ROWTYPE; new_status text; new_low int; new_reason text; msg text;
BEGIN
  SELECT * INTO p FROM feed_policy WHERE id = 1;
  q := round(0.4 * p_ctr + 0.3 * p_lp + 0.3 * p_rel, 2);

  SELECT * INTO s FROM ad_quality_state WHERE ad_id = p_ad FOR UPDATE;
  IF NOT FOUND THEN
    new_low := 0;
    INSERT INTO ad_quality_state (ad_id, status, low_days, quality, reason, updated_day)
    VALUES (p_ad, 'normal', 0, q, '', p_day);
  ELSE
    new_low := s.low_days;
  END IF;

  IF p_neg > p.neg_pause_pct THEN
    new_status := 'paused';
    new_reason := format('负反馈率 %s%% > %s%%', p_neg, p.neg_pause_pct);
  ELSIF q >= p.q_normal THEN
    new_status := 'normal';
    new_low := 0;
    new_reason := '质量分达标';
  ELSIF q >= p.q_throttle THEN
    new_status := 'throttled';
    new_low := 0;
    new_reason := '中等质量，限流 50%';
  ELSE
    new_low := new_low + 1;
    IF new_low >= p.low_days_limit THEN
      new_status := 'paused';
      new_reason := format('连续 %s 天低分', new_low);
    ELSE
      new_status := 'throttled';
      new_reason := '低分限流 50%';
    END IF;
  END IF;

  INSERT INTO ad_quality_daily (ad_id, day, ctr_ratio, lp_score, relevance, neg_rate_pct, quality, state)
  VALUES (p_ad, p_day, p_ctr, p_lp, p_rel, p_neg, q, new_status)
  ON CONFLICT (ad_id, day) DO UPDATE
    SET ctr_ratio = EXCLUDED.ctr_ratio, lp_score = EXCLUDED.lp_score, relevance = EXCLUDED.relevance,
        neg_rate_pct = EXCLUDED.neg_rate_pct, quality = EXCLUDED.quality, state = EXCLUDED.state;

  UPDATE ad_quality_state
     SET status = new_status, low_days = new_low, quality = q, reason = new_reason, updated_day = p_day
   WHERE ad_id = p_ad;

  msg := format('%s %s Q=%s → %s（%s，low_days=%s）', p_day, p_ad, q, new_status, new_reason, new_low);
  RETURN msg;
END $$ LANGUAGE plpgsql;
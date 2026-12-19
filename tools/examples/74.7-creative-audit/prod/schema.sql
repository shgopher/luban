SET client_min_messages = warning;

-- 74.7 创意、素材与广告审核 · 生产版（PostgreSQL 16.16）
-- 表：creative（创意及当前线上版本）、creative_version（每次提交的版本，审过不可改）、
--     qualification（行业资质）、landing_allowlist（落地页白名单）、audit_log（审核流水）。
DROP TABLE IF EXISTS audit_log CASCADE;
DROP TABLE IF EXISTS creative_version CASCADE;
DROP TABLE IF EXISTS creative CASCADE;
DROP TABLE IF EXISTS qualification CASCADE;
DROP TABLE IF EXISTS landing_allowlist CASCADE;
DROP TABLE IF EXISTS required_cert CASCADE;

CREATE TABLE audit_log (
  id          serial PRIMARY KEY,
  creative_id text NOT NULL,
  version     int NOT NULL,
  action      text NOT NULL,
  actor       text NOT NULL,
  detail      text NOT NULL DEFAULT ''
);

CREATE TABLE landing_allowlist (
  domain text PRIMARY KEY
);
INSERT INTO landing_allowlist VALUES ('shop.example.com'), ('www.example.com');

CREATE TABLE required_cert (
  category text PRIMARY KEY,
  cert_name text NOT NULL
);
INSERT INTO required_cert VALUES ('medical', '医疗广告审查证明'), ('financial', '金融许可证');

CREATE TABLE qualification (
  advertiser_id text NOT NULL,
  category      text NOT NULL,
  cert_no       text NOT NULL,
  PRIMARY KEY (advertiser_id, category)
);

CREATE TABLE creative (
  id             text PRIMARY KEY,
  advertiser_id  text NOT NULL,
  name           text NOT NULL,
  state          text NOT NULL DEFAULT 'offline' CHECK (state IN ('running', 'paused', 'offline')),
  active_version int
);

CREATE TABLE creative_version (
  id            serial PRIMARY KEY,
  creative_id   text NOT NULL REFERENCES creative(id),
  version       int  NOT NULL,
  format        text NOT NULL CHECK (format IN ('image', 'video')),
  width         int  NOT NULL DEFAULT 0,
  height        int  NOT NULL DEFAULT 0,
  size_kb       int  NOT NULL DEFAULT 0,
  duration_s    int  NOT NULL DEFAULT 0,
  copy_text     text NOT NULL,
  landing_domain text NOT NULL,
  category      text NOT NULL DEFAULT 'general',
  asset_sha256  text NOT NULL,
  state         text NOT NULL DEFAULT 'pending'
                CHECK (state IN ('pending', 'machine_pass', 'approved', 'rejected', 'superseded')),
  reason        text NOT NULL DEFAULT '',
  reviewer      text NOT NULL DEFAULT '',
  UNIQUE (creative_id, version)
);

-- 在途素材唯一：同一个指纹不能挂在两个未驳回的版本上
CREATE UNIQUE INDEX creative_asset_inflight ON creative_version (asset_sha256) WHERE state <> 'rejected';

-- 已通过 / 已替代版本的内容字段不可改：改创意必须提交新版本
CREATE OR REPLACE FUNCTION creative_version_immutable() RETURNS trigger AS $$
BEGIN
  IF OLD.state IN ('approved', 'superseded') AND (
       NEW.copy_text <> OLD.copy_text OR NEW.asset_sha256 <> OLD.asset_sha256
       OR NEW.landing_domain <> OLD.landing_domain OR NEW.width <> OLD.width
       OR NEW.height <> OLD.height OR NEW.duration_s <> OLD.duration_s OR NEW.format <> OLD.format) THEN
    RAISE EXCEPTION '已审过版本内容不可改: % v%', OLD.creative_id, OLD.version;
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;
CREATE TRIGGER creative_version_immutable
BEFORE UPDATE ON creative_version FOR EACH ROW EXECUTE FUNCTION creative_version_immutable();

-- 提交新版本：自动递增版本号，未驳回的重复素材直接拒绝
CREATE OR REPLACE FUNCTION submit_version(
  p_creative text, p_format text, p_w int, p_h int, p_size_kb int, p_dur int,
  p_copy text, p_domain text, p_category text, p_sha text) RETURNS text AS $$
DECLARE
  v_next int;
  v_id int;
BEGIN
  SELECT COALESCE(max(version), 0) + 1 INTO v_next FROM creative_version WHERE creative_id = p_creative;
  IF EXISTS (SELECT 1 FROM creative_version WHERE asset_sha256 = p_sha AND state <> 'rejected') THEN
    RAISE EXCEPTION '素材重复: sha=% 已被其他版本使用', p_sha;
  END IF;
  INSERT INTO creative_version (creative_id, version, format, width, height, size_kb, duration_s,
                                copy_text, landing_domain, category, asset_sha256)
  VALUES (p_creative, v_next, p_format, p_w, p_h, p_size_kb, p_dur, p_copy, p_domain, p_category, p_sha)
  RETURNING id INTO v_id;
  INSERT INTO audit_log (creative_id, version, action, actor, detail)
  VALUES (p_creative, v_next, 'submit', 'adverser', 'hash=' || p_sha);
  RETURN p_creative || ' v' || v_next;
END $$ LANGUAGE plpgsql;

-- 机审：尺寸 / 大小 / 时长 / 敏感词 / 域名白名单 / 行业资质
CREATE OR REPLACE FUNCTION machine_audit(p_creative text, p_version int) RETURNS text AS $$
DECLARE
  v creative_version%ROWTYPE;
  reasons text[] := ARRAY[]::text[];
  cert text;
BEGIN
  SELECT * INTO v FROM creative_version WHERE creative_id = p_creative AND version = p_version;
  IF NOT FOUND OR v.state <> 'pending' THEN
    RAISE EXCEPTION '只有 pending 版本可以机审: % v%', p_creative, p_version;
  END IF;
  IF v.format = 'image' THEN
    IF v.width < 600 OR v.height < 300 THEN
      reasons := reasons || format('图片尺寸 %sx%s 小于 600x300', v.width, v.height);
    END IF;
    IF v.size_kb > 5120 THEN
      reasons := reasons || '图片超过 5MB';
    END IF;
  ELSIF v.format = 'video' THEN
    IF v.duration_s < 5 OR v.duration_s > 60 THEN
      reasons := reasons || format('视频时长 %ss 不在 5-60s', v.duration_s);
    END IF;
  END IF;
  IF v.copy_text ~ '(最好|国家级|根治|第一)' THEN
    reasons := reasons || ('敏感词[' || substring(v.copy_text FROM '(最好|国家级|根治|第一)') || ']');
  END IF;
  IF NOT EXISTS (SELECT 1 FROM landing_allowlist WHERE domain = v.landing_domain) THEN
    reasons := reasons || ('落地页域名不在白名单:' || v.landing_domain);
  END IF;
  SELECT cert_name INTO cert FROM required_cert WHERE category = v.category;
  IF cert IS NOT NULL AND NOT EXISTS (
       SELECT 1 FROM qualification q JOIN creative c ON c.advertiser_id = q.advertiser_id
        WHERE c.id = p_creative AND q.category = v.category) THEN
    reasons := reasons || ('缺少行业资质:' || cert);
  END IF;

  IF array_length(reasons, 1) > 0 THEN
    UPDATE creative_version SET state = 'rejected', reason = array_to_string(reasons, ';')
     WHERE creative_id = p_creative AND version = p_version;
    INSERT INTO audit_log (creative_id, version, action, actor, detail)
    VALUES (p_creative, p_version, 'machine_audit', 'machine', 'reject: ' || array_to_string(reasons, ';'));
    RETURN 'rejected';
  ELSE
    UPDATE creative_version SET state = 'machine_pass' WHERE creative_id = p_creative AND version = p_version;
    INSERT INTO audit_log (creative_id, version, action, actor, detail)
    VALUES (p_creative, p_version, 'machine_audit', 'machine', 'pass');
    RETURN 'machine_pass';
  END IF;
END $$ LANGUAGE plpgsql;

-- 人工审核：只能审 machine_pass；通过后把旧 active 置 superseded 并切换线上版本
CREATE OR REPLACE FUNCTION manual_audit(p_creative text, p_version int, p_approve boolean, p_reviewer text, p_reason text DEFAULT '')
RETURNS text AS $$
DECLARE
  v creative_version%ROWTYPE;
  old_active int;
BEGIN
  SELECT * INTO v FROM creative_version WHERE creative_id = p_creative AND version = p_version;
  IF NOT FOUND THEN
    RAISE EXCEPTION '版本不存在: % v%', p_creative, p_version;
  END IF;
  IF v.state <> 'machine_pass' THEN
    RAISE EXCEPTION '只有 machine_pass 可进入人工审核: % v% 当前 %', p_creative, p_version, v.state;
  END IF;
  IF NOT p_approve THEN
    UPDATE creative_version SET state = 'rejected', reason = p_reason, reviewer = p_reviewer
     WHERE creative_id = p_creative AND version = p_version;
    INSERT INTO audit_log (creative_id, version, action, actor, detail)
    VALUES (p_creative, p_version, 'manual_audit', p_reviewer, 'reject: ' || p_reason);
    RETURN 'rejected';
  END IF;
  SELECT active_version INTO old_active FROM creative WHERE id = p_creative;
  IF old_active IS NOT NULL THEN
    UPDATE creative_version SET state = 'superseded'
     WHERE creative_id = p_creative AND version = old_active AND state = 'approved';
  END IF;
  UPDATE creative_version SET state = 'approved', reviewer = p_reviewer WHERE creative_id = p_creative AND version = p_version;
  UPDATE creative SET active_version = p_version, state = 'running' WHERE id = p_creative;
  INSERT INTO audit_log (creative_id, version, action, actor, detail)
  VALUES (p_creative, p_version, 'manual_audit', p_reviewer, 'approve -> active');
  RETURN 'approved';
END $$ LANGUAGE plpgsql;

-- 回滚：只能切到已通过 / 已替代版本
CREATE OR REPLACE FUNCTION rollback_creative(p_creative text, p_to int) RETURNS text AS $$
DECLARE
  v_state text;
  old_active int;
BEGIN
  SELECT state INTO v_state FROM creative_version WHERE creative_id = p_creative AND version = p_to;
  IF v_state IS NULL THEN
    RAISE EXCEPTION '版本不存在: % v%', p_creative, p_to;
  END IF;
  IF v_state NOT IN ('approved', 'superseded') THEN
    RAISE EXCEPTION '只能回滚到已通过版本: % v% 当前 %', p_creative, p_to, v_state;
  END IF;
  SELECT active_version INTO old_active FROM creative WHERE id = p_creative;
  UPDATE creative_version SET state = 'superseded' WHERE creative_id = p_creative AND version = old_active AND version <> p_to;
  UPDATE creative_version SET state = 'approved' WHERE creative_id = p_creative AND version = p_to;
  UPDATE creative SET active_version = p_to, state = 'running' WHERE id = p_creative;
  INSERT INTO audit_log (creative_id, version, action, actor, detail)
  VALUES (p_creative, p_to, 'rollback', 'ops', format('from v%s', old_active));
  RETURN format('%s active=v%s', p_creative, p_to);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION set_creative_state(p_creative text, p_state text, p_reason text) RETURNS text AS $$
BEGIN
  UPDATE creative SET state = p_state WHERE id = p_creative;
  INSERT INTO audit_log (creative_id, version, action, actor, detail)
  VALUES (p_creative, COALESCE((SELECT active_version FROM creative WHERE id = p_creative), 0), 'state', 'ops', p_state || ': ' || p_reason);
  RETURN p_state;
END $$ LANGUAGE plpgsql;
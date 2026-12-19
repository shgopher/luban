SET client_min_messages = warning;

-- 72.8 区域内容与法律合规 · 生产版建表（PostgreSQL 16）
DROP TABLE IF EXISTS audit_log CASCADE;
DROP TABLE IF EXISTS content_restriction CASCADE;
DROP TABLE IF EXISTS takedown_ticket CASCADE;
DROP TABLE IF EXISTS takedown_transition CASCADE;
DROP TABLE IF EXISTS adequacy_region CASCADE;
DROP TABLE IF EXISTS age_rule CASCADE;
DROP TABLE IF EXISTS region_content_block CASCADE;
DROP TABLE IF EXISTS sanction_list CASCADE;
DROP TABLE IF EXISTS content_item CASCADE;
DROP TABLE IF EXISTS policy_config CASCADE;

CREATE TABLE policy_config (
  key   text PRIMARY KEY,
  value text NOT NULL
);
INSERT INTO policy_config VALUES ('version', 'v3'), ('mode', 'enforce'); -- mode: enforce | observe

-- 虚构代码示例；上线必须接官方名单与定期同步
CREATE TABLE sanction_list (
  entry text PRIMARY KEY,
  kind  text NOT NULL CHECK (kind IN ('region', 'entity')),
  note  text NOT NULL
);

CREATE TABLE region_content_block (
  region text NOT NULL,
  tag    text NOT NULL,
  note   text NOT NULL,
  PRIMARY KEY (region, tag)
);

CREATE TABLE age_rule (
  region                 text PRIMARY KEY,
  min_age                int NOT NULL CHECK (min_age >= 0),
  parental_consent_below int NOT NULL CHECK (parental_consent_below >= 0)
);

CREATE TABLE adequacy_region (
  region text PRIMARY KEY
);

CREATE TABLE content_item (
  content_id text PRIMARY KEY,
  age_rating int NOT NULL CHECK (age_rating IN (0, 13, 16, 18)),
  tags       text[] NOT NULL DEFAULT '{}',
  data_class text NOT NULL CHECK (data_class IN ('public', 'personal'))
);

CREATE TABLE content_restriction (
  content_id text NOT NULL REFERENCES content_item(content_id),
  region     text NOT NULL,
  ticket_id  text NOT NULL,
  created_at timestamptz NOT NULL,
  PRIMARY KEY (content_id, region)
);

CREATE TABLE takedown_transition (
  from_state text NOT NULL,
  event      text NOT NULL,
  to_state   text NOT NULL,
  PRIMARY KEY (from_state, event)
);
INSERT INTO takedown_transition VALUES
 ('received',           'validate',         'validated'),
 ('received',           'reject',           'rejected'),
 ('validated',          'reject',           'rejected'),
 ('validated',          'preserve_evidence','evidence_preserved'),
 ('evidence_preserved', 'restrict',         'restricted'),
 ('restricted',         'notify',           'notified'),
 ('notified',           'appeal',           'appeal_open'),
 ('appeal_open',        'start_review',     'under_review'),
 ('under_review',       'restore',          'restored'),
 ('under_review',       'uphold',           'upheld');

CREATE TABLE takedown_ticket (
  ticket_id     text PRIMARY KEY,
  content_id    text NOT NULL REFERENCES content_item(content_id),
  region        text NOT NULL,
  source        text NOT NULL,
  received_at   timestamptz NOT NULL,
  due_at        timestamptz NOT NULL,
  state         text NOT NULL DEFAULT 'received'
                CHECK (state IN ('received', 'validated', 'rejected', 'evidence_preserved',
                                 'restricted', 'notified', 'appeal_open', 'under_review',
                                 'restored', 'upheld')),
  evidence_hash text,
  decision_note text,
  updated_at    timestamptz
);

CREATE OR REPLACE FUNCTION takedown_guard() RETURNS trigger AS $$
BEGIN
  IF NEW.state <> OLD.state AND NOT EXISTS (
       SELECT 1 FROM takedown_transition WHERE from_state = OLD.state AND to_state = NEW.state) THEN
    RAISE EXCEPTION '非法下架状态迁移: % -> %（工单 %）', OLD.state, NEW.state, OLD.ticket_id;
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

CREATE TRIGGER trg_takedown_guard
BEFORE UPDATE OF state ON takedown_ticket
FOR EACH ROW EXECUTE FUNCTION takedown_guard();

CREATE TABLE audit_log (
  log_id serial PRIMARY KEY,
  at     timestamptz NOT NULL,
  actor  text NOT NULL,
  action text NOT NULL,
  detail text NOT NULL
);

CREATE OR REPLACE FUNCTION evaluate_access(
  p_content text, p_region text, p_age int, p_consent boolean, p_parental boolean)
RETURNS TABLE(decision text, reason text, policy_version text) AS $$
DECLARE c content_item; v_mode text; v_ver text; v_deny text;
        v_min int; v_pb int; v_has_age boolean := false;
BEGIN
  SELECT value INTO v_mode FROM policy_config WHERE key = 'mode';
  SELECT value INTO v_ver FROM policy_config WHERE key = 'version';
  SELECT * INTO c FROM content_item WHERE content_id = p_content;
  IF NOT FOUND THEN
    RAISE EXCEPTION '内容不存在: %', p_content;
  END IF;

  IF EXISTS (SELECT 1 FROM sanction_list WHERE entry = p_region) THEN
    v_deny := 'sanctions:' || p_region;
  END IF;
  IF v_deny IS NULL AND EXISTS (
       SELECT 1 FROM region_content_block b WHERE b.region = p_region AND b.tag = ANY(c.tags)) THEN
    SELECT 'region_block:' || b.tag INTO v_deny
      FROM region_content_block b WHERE b.region = p_region AND b.tag = ANY(c.tags) LIMIT 1;
  END IF;
  IF v_deny IS NULL AND EXISTS (
       SELECT 1 FROM content_restriction cr WHERE cr.content_id = p_content AND cr.region = p_region) THEN
    SELECT 'takedown:' || cr.ticket_id INTO v_deny
      FROM content_restriction cr WHERE cr.content_id = p_content AND cr.region = p_region LIMIT 1;
  END IF;
  IF v_deny IS NULL THEN
    SELECT min_age, parental_consent_below INTO v_min, v_pb
      FROM age_rule WHERE region = p_region;
    IF FOUND THEN
      IF p_age < v_min THEN
        IF p_age < v_pb AND p_parental THEN
          -- 家长同意放行
        ELSE
          v_deny := 'minor_age:' || v_min;
        END IF;
      END IF;
    END IF;
  END IF;
  IF v_deny IS NULL AND c.data_class = 'personal'
     AND NOT EXISTS (SELECT 1 FROM adequacy_region WHERE region = p_region) AND NOT p_consent THEN
    v_deny := 'data_localization';
  END IF;

  IF v_deny IS NOT NULL THEN
    IF v_mode = 'observe' THEN
      RETURN QUERY SELECT 'allow'::text, 'observe: would deny (' || v_deny || ')', v_ver;
      RETURN;
    ELSE
      RETURN QUERY SELECT 'deny'::text, v_deny, v_ver;
      RETURN;
    END IF;
  END IF;
  RETURN QUERY SELECT 'allow'::text, 'ok'::text, v_ver;
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION open_takedown(
  p_ticket text, p_content text, p_region text, p_source text,
  p_received timestamptz, p_due_hours int)
RETURNS text AS $$
BEGIN
  INSERT INTO takedown_ticket (ticket_id, content_id, region, source, received_at, due_at, state, updated_at)
  VALUES (p_ticket, p_content, p_region, p_source, p_received,
          p_received + make_interval(hours => p_due_hours), 'received', p_received);
  INSERT INTO audit_log (at, actor, action, detail)
  VALUES (p_received, 'system', 'takedown:open', p_ticket || ' ' || p_content || '/' || p_region);
  RETURN p_ticket;
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION move_takedown(
  p_ticket text, p_event text, p_actor text, p_note text, p_at timestamptz)
RETURNS text AS $$
DECLARE t takedown_ticket; v_to text;
BEGIN
  SELECT * INTO t FROM takedown_ticket WHERE ticket_id = p_ticket FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION '工单不存在: %', p_ticket;
  END IF;
  SELECT to_state INTO v_to FROM takedown_transition WHERE from_state = t.state AND event = p_event;
  IF v_to IS NULL THEN
    RAISE EXCEPTION '非法下架状态迁移: % 在 % 收到事件 %', p_ticket, t.state, p_event;
  END IF;
  UPDATE takedown_ticket
     SET state = v_to,
         evidence_hash = CASE WHEN p_event = 'preserve_evidence' THEN COALESCE(p_note, evidence_hash) ELSE evidence_hash END,
         decision_note = CASE WHEN p_event IN ('reject', 'restore', 'uphold', 'restrict') THEN p_note ELSE decision_note END,
         updated_at = p_at
   WHERE ticket_id = p_ticket;

  IF p_event = 'restrict' THEN
    INSERT INTO content_restriction (content_id, region, ticket_id, created_at)
    VALUES (t.content_id, t.region, p_ticket, p_at)
    ON CONFLICT (content_id, region) DO UPDATE SET ticket_id = EXCLUDED.ticket_id, created_at = EXCLUDED.created_at;
  ELSIF p_event = 'restore' THEN
    DELETE FROM content_restriction WHERE ticket_id = p_ticket;
  END IF;

  INSERT INTO audit_log (at, actor, action, detail)
  VALUES (p_at, p_actor, 'takedown:' || p_event, p_ticket || ' ' || t.state || ' -> ' || v_to || ' ' || COALESCE(p_note, ''));
  RETURN v_to;
END $$ LANGUAGE plpgsql;

-- SLA：仍在 received/validated/evidence_preserved 且已过 due_at 的工单
CREATE OR REPLACE FUNCTION overdue_tickets(p_now timestamptz)
RETURNS TABLE(ticket_id text, state text, due_at timestamptz, hours_late numeric) AS $$
  SELECT t.ticket_id, t.state, t.due_at,
         round(EXTRACT(EPOCH FROM (p_now - t.due_at)) / 3600.0, 2)
    FROM takedown_ticket t
   WHERE t.state IN ('received', 'validated', 'evidence_preserved')
     AND p_now > t.due_at
   ORDER BY t.ticket_id;
$$ LANGUAGE sql;

CREATE OR REPLACE FUNCTION set_policy_mode(p_mode text) RETURNS void AS $$
BEGIN
  IF p_mode NOT IN ('enforce', 'observe') THEN
    RAISE EXCEPTION 'mode 只能是 enforce 或 observe: %', p_mode;
  END IF;
  UPDATE policy_config SET value = p_mode WHERE key = 'mode';
END $$ LANGUAGE plpgsql;
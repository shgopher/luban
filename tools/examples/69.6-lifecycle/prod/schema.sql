-- 69.6 设备生命周期与台账 生产版表结构（PostgreSQL 16）
SET client_min_messages = warning;
DROP TABLE IF EXISTS device_event, activation_req, telemetry, device, allowed_transition CASCADE;

CREATE TABLE device (
  serial            text PRIMARY KEY CHECK (serial ~ '^D-[0-9]{4}$'),
  model             text NOT NULL CHECK (length(trim(model)) > 0),
  state             text NOT NULL CHECK (state IN ('registered','activated','bound','retired','scrapped')),
  owner_name        text,
  site              text,
  activated_at      timestamptz,
  retire_at         timestamptz,
  data_purge_after  date,
  ledger_keep_until date,
  purged_rows       bigint NOT NULL DEFAULT 0,
  created_at        timestamptz NOT NULL,
  CHECK (state <> 'bound' OR (owner_name IS NOT NULL AND site IS NOT NULL))
);

-- 激活请求号幂等表：同一个 req_id 只允许生效一次
CREATE TABLE activation_req (
  req_id text PRIMARY KEY,
  serial text NOT NULL REFERENCES device(serial)
);

-- 每个设备一批遥测聚合行（生产里是时序库 / 分区表，这里用一张小表演示保留期删除）
CREATE TABLE telemetry (
  serial text NOT NULL REFERENCES device(serial),
  day    date NOT NULL,
  rows   bigint NOT NULL CHECK (rows >= 0),
  PRIMARY KEY (serial, day)
);

-- 只追加台账：谁、在什么时候、把哪台设备从什么状态改成什么状态、依据是什么
CREATE TABLE device_event (
  id         bigserial PRIMARY KEY,
  serial     text NOT NULL REFERENCES device(serial),
  action     text NOT NULL,
  from_state text,
  to_state   text NOT NULL,
  operator   text NOT NULL,
  at         timestamptz NOT NULL,
  note       text
);

-- 台账不可改不可删：合规证据一旦写入就固定
CREATE OR REPLACE FUNCTION deny_device_event_change() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'device_event 是只追加台账，禁止 % 操作', TG_OP;
END $$ LANGUAGE plpgsql;

CREATE TRIGGER trg_device_event_append_only
BEFORE UPDATE OR DELETE ON device_event
FOR EACH ROW EXECUTE FUNCTION deny_device_event_change();

-- 允许的状态迁移：触发器只认这张表
CREATE TABLE allowed_transition (
  from_state text NOT NULL,
  event      text NOT NULL,
  to_state   text NOT NULL,
  PRIMARY KEY (from_state, event)
);

INSERT INTO allowed_transition(from_state, event, to_state) VALUES
  ('registered','activate','activated'),
  ('activated', 'bind',    'bound'),
  ('retired',   'bind',    'bound'),
  ('bound',     'transfer','bound'),
  ('bound',     'retire',  'retired'),
  ('activated', 'retire',  'retired'),
  ('retired',   'scrap',   'scrapped'),
  ('registered','scrap',   'scrapped');

CREATE OR REPLACE FUNCTION device_state_guard() RETURNS trigger AS $$
BEGIN
  IF NEW.state <> OLD.state THEN
    IF NOT EXISTS (SELECT 1 FROM allowed_transition WHERE from_state = OLD.state AND to_state = NEW.state) THEN
      RAISE EXCEPTION '非法状态迁移: % -> % (device %)', OLD.state, NEW.state, OLD.serial;
    END IF;
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

CREATE TRIGGER trg_device_state_guard
BEFORE UPDATE OF state ON device
FOR EACH ROW EXECUTE FUNCTION device_state_guard();

-- 批量导入单台：格式校验 + 已存在幂等返回
CREATE OR REPLACE FUNCTION import_device(p_serial text, p_model text, p_at timestamptz, p_operator text DEFAULT 'importer')
RETURNS text AS $$
DECLARE v_d device;
BEGIN
  IF p_serial !~ '^D-[0-9]{4}$' OR length(trim(coalesce(p_model,''))) = 0 THEN
    RETURN format('  %s import %-10s 拒绝：序列号格式不合法（要 D-四位数字）或型号为空', p_at::date, p_serial);
  END IF;
  SELECT * INTO v_d FROM device WHERE serial = p_serial;
  IF FOUND THEN
    RETURN format('  %s import %-10s 幂等返回已有设备（state=%s），不新建', p_at::date, p_serial, v_d.state);
  END IF;
  INSERT INTO device(serial, model, state, created_at) VALUES (p_serial, p_model, 'registered', p_at);
  INSERT INTO device_event(serial, action, from_state, to_state, operator, at, note)
  VALUES (p_serial, 'import', NULL, 'registered', p_operator, p_at, 'model=' || p_model);
  RETURN format('  %s import %-10s 新建 → registered（model=%s）', p_at::date, p_serial, p_model);
END $$ LANGUAGE plpgsql;

-- 激活：错码拒绝，重复 req_id 幂等
CREATE OR REPLACE FUNCTION activate_device(p_serial text, p_code text, p_req text, p_at timestamptz, p_operator text DEFAULT 'installer')
RETURNS text AS $$
DECLARE v_d device; v_used text;
BEGIN
  SELECT * INTO v_d FROM device WHERE serial = p_serial FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION '激活被拒: 设备 % 不存在', p_serial;
  END IF;
  SELECT serial INTO v_used FROM activation_req WHERE req_id = p_req;
  IF FOUND THEN
    RETURN format('  %s activate %s 幂等：req=%s 已用于 %s，不重复写台账', p_at::date, p_serial, p_req, v_used);
  END IF;
  IF v_d.state <> 'registered' THEN
    RAISE EXCEPTION '激活被拒: % 当前 state=%，只有 registered 能激活', p_serial, v_d.state;
  END IF;
  IF p_code <> 'AC-' || substring(p_serial FROM 3) || '-9f2a' THEN
    RAISE EXCEPTION '激活被拒: % 激活码错误', p_serial;
  END IF;
  UPDATE device SET state = 'activated', activated_at = p_at WHERE serial = p_serial;
  INSERT INTO activation_req(req_id, serial) VALUES (p_req, p_serial);
  INSERT INTO device_event(serial, action, from_state, to_state, operator, at, note)
  VALUES (p_serial, 'activate', 'registered', 'activated', p_operator, p_at, 'req=' || p_req);
  RETURN format('  %s activate %s registered → activated（req=%s）', p_at::date, p_serial, p_req);
END $$ LANGUAGE plpgsql;

-- 绑定：activated / retired → bound，同时写责任人与位置
CREATE OR REPLACE FUNCTION bind_device(p_serial text, p_owner text, p_site text, p_at timestamptz, p_operator text DEFAULT 'ops-admin')
RETURNS text AS $$
DECLARE v_d device;
BEGIN
  SELECT * INTO v_d FROM device WHERE serial = p_serial FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '绑定被拒: 设备 % 不存在', p_serial; END IF;
  IF v_d.state NOT IN ('activated','retired') THEN
    RAISE EXCEPTION '绑定被拒: % 当前 state=%，只有 activated / retired 能绑定（已绑定请用 transfer）', p_serial, v_d.state;
  END IF;
  UPDATE device SET state = 'bound', owner_name = p_owner, site = p_site,
                    retire_at = NULL, data_purge_after = NULL, ledger_keep_until = NULL
   WHERE serial = p_serial;
  INSERT INTO device_event(serial, action, from_state, to_state, operator, at, note)
  VALUES (p_serial, 'bind', v_d.state, 'bound', p_operator, p_at, 'owner=' || p_owner || ' site=' || p_site);
  RETURN format('  %s bind %s %s → bound（责任人=%s，位置=%s）', p_at::date, p_serial, v_d.state, p_owner, p_site);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION transfer_device(p_serial text, p_new_owner text, p_at timestamptz, p_operator text DEFAULT 'ops-admin')
RETURNS text AS $$
DECLARE v_d device;
BEGIN
  SELECT * INTO v_d FROM device WHERE serial = p_serial FOR UPDATE;
  IF NOT FOUND OR v_d.state <> 'bound' THEN
    RAISE EXCEPTION '转移被拒: 只有 bound 能转责任人';
  END IF;
  UPDATE device SET state = 'bound', owner_name = p_new_owner WHERE serial = p_serial;
  INSERT INTO device_event(serial, action, from_state, to_state, operator, at, note)
  VALUES (p_serial, 'transfer', 'bound', 'bound', p_operator, p_at, 'owner ' || v_d.owner_name || ' -> ' || p_new_owner);
  RETURN format('  %s transfer %s 责任人 %s → %s（state 仍为 bound）', p_at::date, p_serial, v_d.owner_name, p_new_owner);
END $$ LANGUAGE plpgsql;

-- 退役：写退役时间、遥测保留到期日（+180 天）与台账保留到期日（+5 年）
CREATE OR REPLACE FUNCTION retire_device(p_serial text, p_reason text, p_at timestamptz, p_operator text DEFAULT 'ops-admin')
RETURNS text AS $$
DECLARE v_d device;
BEGIN
  SELECT * INTO v_d FROM device WHERE serial = p_serial FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '退役被拒: 设备 % 不存在', p_serial; END IF;
  IF v_d.state NOT IN ('bound','activated') THEN
    RAISE EXCEPTION '退役被拒: % 当前 state=%，不能退役', p_serial, v_d.state;
  END IF;
  UPDATE device SET state = 'retired', retire_at = p_at,
                    data_purge_after = (p_at::date + 180),
                    ledger_keep_until = (p_at::date + interval '5 years')::date
   WHERE serial = p_serial;
  INSERT INTO device_event(serial, action, from_state, to_state, operator, at, note)
  VALUES (p_serial, 'retire', v_d.state, 'retired', p_operator, p_at, 'reason=' || p_reason);
  RETURN format('  %s retire %s %s → retired（原因=%s，遥测保留到 %s，台账保留到 %s）',
                p_at::date, p_serial, v_d.state, p_reason, (p_at::date + 180), (p_at::date + interval '5 years')::date);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION scrap_device(p_serial text, p_reason text, p_at timestamptz, p_operator text DEFAULT 'ops-admin')
RETURNS text AS $$
DECLARE v_d device;
BEGIN
  SELECT * INTO v_d FROM device WHERE serial = p_serial FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '报废被拒: 设备 % 不存在', p_serial; END IF;
  IF v_d.state NOT IN ('retired','registered') THEN
    RAISE EXCEPTION '报废被拒: % 当前 state=%，只有 retired / registered 能报废', p_serial, v_d.state;
  END IF;
  UPDATE device SET state = 'scrapped' WHERE serial = p_serial;
  INSERT INTO device_event(serial, action, from_state, to_state, operator, at, note)
  VALUES (p_serial, 'scrap', v_d.state, 'scrapped', p_operator, p_at, 'reason=' || p_reason);
  RETURN format('  %s scrap %s %s → scrapped（终态，不可再激活 / 绑定）', p_at::date, p_serial, v_d.state);
END $$ LANGUAGE plpgsql;

-- 遥测清理：保留期满才允许删遥测；台账一条不删
CREATE OR REPLACE FUNCTION purge_data(p_serial text, p_at timestamptz, p_operator text DEFAULT 'scheduler')
RETURNS text AS $$
DECLARE v_d device; v_rows bigint;
BEGIN
  SELECT * INTO v_d FROM device WHERE serial = p_serial FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '清理被拒: 设备 % 不存在', p_serial; END IF;
  IF v_d.state NOT IN ('retired','scrapped') THEN
    RAISE EXCEPTION '清理被拒: 设备仍在用（state=%），不能删数据', v_d.state;
  END IF;
  IF p_at::date < v_d.data_purge_after THEN
    RAISE EXCEPTION '清理被拒: 遥测保留期到 % 才满（当前 %）', v_d.data_purge_after, p_at::date;
  END IF;
  SELECT coalesce(sum(rows),0) INTO v_rows FROM telemetry WHERE serial = p_serial;
  DELETE FROM telemetry WHERE serial = p_serial;
  UPDATE device SET purged_rows = v_rows WHERE serial = p_serial;
  INSERT INTO device_event(serial, action, from_state, to_state, operator, at, note)
  VALUES (p_serial, 'purge_data', v_d.state, v_d.state, p_operator, p_at,
          format('telemetry rows=%s purged; ledger kept until %s', v_rows, v_d.ledger_keep_until));
  RETURN format('  %s purge_data %s 清理遥测 %s 行（台账保留到 %s，不随遥测一起删）',
                p_at::date, p_serial, v_rows, v_d.ledger_keep_until);
END $$ LANGUAGE plpgsql;
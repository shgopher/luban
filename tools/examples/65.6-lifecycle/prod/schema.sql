-- 65.6 租户生命周期与开通 生产版表结构（PostgreSQL 16）
SET client_min_messages = warning;
DROP TABLE IF EXISTS tenant_event, provisioning_step, export_handover, tenant, allowed_transition CASCADE;
DROP SEQUENCE IF EXISTS tenant_seq;

CREATE SEQUENCE tenant_seq START 1;

CREATE TABLE tenant (
  tenant_id      text PRIMARY KEY,
  name           text NOT NULL,
  request_id     text NOT NULL UNIQUE,             -- 申请单号幂等键
  state          text NOT NULL CHECK (state IN (
                   'requested','approved','rejected','provisioning','provisioning_failed',
                   'trial','active','grace','suspended','closing','closed','purged')),
  trial_ends_at  date,
  grace_ends_at  date,
  closing_ends_at date,
  closed_at      date,
  created_at     timestamptz NOT NULL
);

CREATE TABLE tenant_event (
  id         bigserial PRIMARY KEY,
  tenant_id  text NOT NULL REFERENCES tenant(tenant_id),
  from_state text,
  to_state   text NOT NULL,
  event      text NOT NULL,
  operator   text NOT NULL,
  at         timestamptz NOT NULL,
  detail     text
);

CREATE TABLE provisioning_step (
  tenant_id text NOT NULL REFERENCES tenant(tenant_id),
  step_no   int  NOT NULL,
  step_name text NOT NULL,
  status    text NOT NULL CHECK (status IN ('running', 'done', 'failed', 'compensated')),
  PRIMARY KEY (tenant_id, step_no)
);

CREATE TABLE export_handover (
  tenant_id    text PRIMARY KEY REFERENCES tenant(tenant_id),
  rows_count   bigint NOT NULL CHECK (rows_count >= 0),
  sha256       text   NOT NULL,
  delivered_at timestamptz
);

-- 允许的状态迁移：触发器只认这张表，应用代码写错状态直接报错
CREATE TABLE allowed_transition (
  from_state text NOT NULL,
  event      text NOT NULL,
  to_state   text NOT NULL,
  PRIMARY KEY (from_state, event)
);

INSERT INTO allowed_transition(from_state, event, to_state) VALUES
  ('requested',          'approve',          'approved'),
  ('requested',          'reject',           'rejected'),
  ('approved',           'start_provision',  'provisioning'),
  ('provisioning',       'complete_provision', 'trial'),
  ('provisioning',       'fail_provision',   'provisioning_failed'),
  ('provisioning_failed','start_provision',  'provisioning'),
  ('trial',              'pay',              'active'),
  ('trial',              'trial_expired',    'suspended'),
  ('trial',              'cancel',           'closing'),
  ('active',             'overdue',          'grace'),
  ('active',             'cancel',           'closing'),
  ('grace',              'pay',              'active'),
  ('grace',              'grace_expired',    'suspended'),
  ('grace',              'cancel',           'closing'),
  ('suspended',          'pay',              'active'),
  ('suspended',          'cancel',           'closing'),
  ('closing',            'cancel_withdraw',  'active'),
  ('closing',            'close_confirmed',  'closed'),
  ('closed',             'purge_due',        'purged');

CREATE OR REPLACE FUNCTION tenant_state_guard() RETURNS trigger AS $$
BEGIN
  IF NEW.state <> OLD.state THEN
    IF NOT EXISTS (SELECT 1 FROM allowed_transition WHERE from_state = OLD.state AND to_state = NEW.state) THEN
      RAISE EXCEPTION '非法状态迁移: % -> % (tenant %)', OLD.state, NEW.state, OLD.tenant_id;
    END IF;
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

CREATE TRIGGER trg_tenant_state_guard
BEFORE UPDATE OF state ON tenant
FOR EACH ROW EXECUTE FUNCTION tenant_state_guard();

-- 申请：request_id 唯一，重复提交返回同一个租户
CREATE OR REPLACE FUNCTION apply_tenant(p_request text, p_name text, p_at timestamptz)
RETURNS text AS $$
DECLARE
  v_id   text;
  v_t    tenant;
BEGIN
  SELECT * INTO v_t FROM tenant WHERE request_id = p_request;
  IF FOUND THEN
    RETURN format('  %s 重复申请 %s → 返回已有租户 %s（state=%s），不新建',
                  p_at::date, p_request, v_t.tenant_id, v_t.state);
  END IF;
  v_id := 't-' || lpad(nextval('tenant_seq')::text, 3, '0');
  INSERT INTO tenant(tenant_id, name, request_id, state, created_at)
  VALUES (v_id, p_name, p_request, 'requested', p_at);
  INSERT INTO tenant_event(tenant_id, from_state, to_state, event, operator, at, detail)
  VALUES (v_id, NULL, 'requested', 'apply', 'customer', p_at, p_name);
  RETURN format('  %s %s 提交申请 %s（%s）→ requested', p_at::date, v_id, p_request, p_name);
END $$ LANGUAGE plpgsql;

-- 通用迁移：校验允许表，并按目标状态写到期日
CREATE OR REPLACE FUNCTION transition_tenant(p_tenant text, p_event text, p_at timestamptz, p_operator text DEFAULT 'system')
RETURNS text AS $$
DECLARE
  v_t       tenant;
  v_from    text;
  v_to      text;
BEGIN
  SELECT * INTO v_t FROM tenant WHERE tenant_id = p_tenant FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION '租户不存在: %', p_tenant;
  END IF;
  v_from := v_t.state;
  SELECT to_state INTO v_to FROM allowed_transition WHERE from_state = v_from AND event = p_event;
  IF NOT FOUND THEN
    RAISE EXCEPTION '动作被拒: % 当前 state=%，不能执行 %', p_tenant, v_from, p_event;
  END IF;

  IF p_event = 'overdue' THEN
    UPDATE tenant SET state = v_to, grace_ends_at = p_at::date + 7 WHERE tenant_id = p_tenant;
  ELSIF p_event = 'cancel' THEN
    UPDATE tenant SET state = v_to, closing_ends_at = p_at::date + 30 WHERE tenant_id = p_tenant;
  ELSIF p_event = 'close_confirmed' THEN
    IF p_at::date < v_t.closing_ends_at THEN
      RAISE EXCEPTION '关闭被拒: 冷静期到 % 才满', v_t.closing_ends_at;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM export_handover WHERE tenant_id = p_tenant AND delivered_at IS NOT NULL) THEN
      RAISE EXCEPTION '关闭被拒: 导出交接还没完成（没有交接回执）';
    END IF;
    UPDATE tenant SET state = v_to, closed_at = p_at::date WHERE tenant_id = p_tenant;
  ELSIF p_event = 'purge_due' THEN
    IF p_at::date < (v_t.closed_at + interval '5 years')::date THEN
      RAISE EXCEPTION '彻底删除被拒: 账务凭证保留期到 %', (v_t.closed_at + interval '5 years')::date;
    END IF;
    UPDATE tenant SET state = v_to WHERE tenant_id = p_tenant;
  ELSIF p_event = 'complete_provision' THEN
    UPDATE tenant SET state = v_to, trial_ends_at = p_at::date + 14 WHERE tenant_id = p_tenant;
  ELSE
    UPDATE tenant SET state = v_to WHERE tenant_id = p_tenant;
  END IF;

  INSERT INTO tenant_event(tenant_id, from_state, to_state, event, operator, at)
  VALUES (p_tenant, v_from, v_to, p_event, p_operator, p_at);
  RETURN format('  %s %s %s → %s（%s）', p_at::date, p_tenant, v_from, v_to, p_event);
END $$ LANGUAGE plpgsql;

-- 开通流水线：4 步，任一步失败就逆序补偿已完成的步骤；可在第 p_fail_step 步注入失败
CREATE OR REPLACE FUNCTION provision_tenant(p_tenant text, p_fail_step int, p_at timestamptz)
RETURNS text AS $$
DECLARE
  v_steps text[] := ARRAY['创建租户元数据','初始化默认配置','创建首位管理员','写入试用配额'];
  v_t     tenant;
  i       int;
  v_msg   text;
BEGIN
  SELECT * INTO v_t FROM tenant WHERE tenant_id = p_tenant FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION '租户不存在: %', p_tenant;
  END IF;
  IF v_t.state NOT IN ('approved','provisioning_failed') THEN
    RAISE EXCEPTION '开通被拒: % 当前 state=%，只有 approved / provisioning_failed 能开通', p_tenant, v_t.state;
  END IF;
  v_msg := transition_tenant(p_tenant, 'start_provision', p_at, 'provisioner');

  FOR i IN 1..array_length(v_steps, 1) LOOP
    IF i = p_fail_step THEN
      INSERT INTO provisioning_step(tenant_id, step_no, step_name, status)
      VALUES (p_tenant, i, v_steps[i], 'failed')
      ON CONFLICT (tenant_id, step_no) DO UPDATE SET status = 'failed';
      UPDATE provisioning_step SET status = 'compensated'
       WHERE tenant_id = p_tenant AND step_no < i AND status = 'done';
      v_msg := v_msg || E'\n' || format('  %s %s 开通第 %s 步「%s」失败 → 已完成的步骤置 compensated', p_at::date, p_tenant, i, v_steps[i]);
      v_msg := v_msg || E'\n' || transition_tenant(p_tenant, 'fail_provision', p_at, 'provisioner');
      RETURN v_msg;
    END IF;
    INSERT INTO provisioning_step(tenant_id, step_no, step_name, status)
    VALUES (p_tenant, i, v_steps[i], 'done')
    ON CONFLICT (tenant_id, step_no) DO UPDATE SET status = 'done';
  END LOOP;
  v_msg := v_msg || E'\n' || transition_tenant(p_tenant, 'complete_provision', p_at, 'provisioner');
  RETURN v_msg || E'\n' || format('      试用期到 %s（14 天）', (p_at::date + 14));
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION deliver_export(p_tenant text, p_rows bigint, p_sha256 text, p_at timestamptz)
RETURNS text AS $$
BEGIN
  INSERT INTO export_handover(tenant_id, rows_count, sha256, delivered_at)
  VALUES (p_tenant, p_rows, p_sha256, p_at)
  ON CONFLICT (tenant_id) DO UPDATE SET rows_count = EXCLUDED.rows_count, sha256 = EXCLUDED.sha256, delivered_at = EXCLUDED.delivered_at;
  RETURN format('  %s %s 导出交接完成：%s 行，SHA-256=%s 已签收', p_at::date, p_tenant, p_rows, left(p_sha256, 12) || '…');
END $$ LANGUAGE plpgsql;
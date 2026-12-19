-- 02_audit.sql：只追加审计表 + 哈希链 + 禁止改删触发器（在 auditdb 执行）
CREATE TABLE audit_log (
  seq         bigserial PRIMARY KEY,
  occurred_at timestamptz NOT NULL,                 -- 业务发生时间（应用传入）
  recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(), -- 落库时间（数据库给）
  actor       text NOT NULL,
  action      text NOT NULL,
  detail      text NOT NULL,
  prev_hash   char(64) NOT NULL,
  hash        char(64) NOT NULL
);

-- 插入前自动接链：prev_hash 取上一条的 hash（第一条取 64 个 0），
-- hash = sha256(prev_hash|actor|action|detail)。advisory lock 让并发插入也排成一条链。
CREATE OR REPLACE FUNCTION audit_chain_bi() RETURNS trigger AS $$
DECLARE
  v_prev char(64);
BEGIN
  PERFORM pg_advisory_xact_lock(765001);
  SELECT hash INTO v_prev FROM audit_log ORDER BY seq DESC LIMIT 1;
  IF v_prev IS NULL THEN
    v_prev := repeat('0', 64);
  END IF;
  NEW.prev_hash := v_prev;
  NEW.hash := encode(sha256(convert_to(
      v_prev || '|' || NEW.actor || '|' || NEW.action || '|' || NEW.detail, 'UTF8')), 'hex');
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_audit_chain_bi BEFORE INSERT ON audit_log
FOR EACH ROW EXECUTE FUNCTION audit_chain_bi();

-- 改、删、清空一律拒绝：普通账号和超级用户都先被这道触发器挡住
CREATE OR REPLACE FUNCTION audit_append_only() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'audit_log is append-only: % denied', TG_OP;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_audit_append_only BEFORE UPDATE OR DELETE ON audit_log
FOR EACH ROW EXECUTE FUNCTION audit_append_only();
CREATE TRIGGER trg_audit_no_truncate BEFORE TRUNCATE ON audit_log
FOR EACH STATEMENT EXECUTE FUNCTION audit_append_only();

-- 权限层：应用账号只有 SELECT / INSERT
GRANT USAGE ON SCHEMA public TO app_role;
GRANT SELECT, INSERT ON audit_log TO app_role;
GRANT USAGE, SELECT ON SEQUENCE audit_log_seq_seq TO app_role;
REVOKE UPDATE, DELETE, TRUNCATE ON audit_log FROM app_role;
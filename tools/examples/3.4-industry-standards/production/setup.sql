\set ON_ERROR_STOP on
DROP TABLE IF EXISTS records, audit_log CASCADE;
DROP FUNCTION IF EXISTS min_retention(text), can_delete(records), gate_delete(), audit_append_only();
CREATE TABLE records (
  id bigserial PRIMARY KEY,
  kind text NOT NULL,
  created_at timestamptz NOT NULL,
  legal_hold boolean NOT NULL DEFAULT false,
  note text
);
CREATE TABLE audit_log (
  id bigserial PRIMARY KEY,
  at timestamptz NOT NULL DEFAULT now(),
  actor text NOT NULL,
  action text NOT NULL
);
CREATE FUNCTION min_retention(k text) RETURNS interval AS $$
  SELECT CASE k
    WHEN 'payment_txn' THEN interval '10 years'
    WHEN 'medical_record' THEN interval '30 years'
    WHEN 'order' THEN interval '3 years'
    ELSE interval '0'
  END
$$ LANGUAGE sql IMMUTABLE;
CREATE FUNCTION can_delete(r records) RETURNS boolean AS $$
  SELECT (NOT r.legal_hold) AND (now() - r.created_at >= min_retention(r.kind))
$$ LANGUAGE sql STABLE;
CREATE FUNCTION gate_delete() RETURNS trigger AS $$
BEGIN
  IF NOT can_delete(OLD) THEN
    RAISE EXCEPTION 'retention gate: kind=% keep=% age=% legal_hold=%',
      OLD.kind, min_retention(OLD.kind), now()-OLD.created_at, OLD.legal_hold
      USING ERRCODE = 'check_violation';
  END IF;
  INSERT INTO audit_log(actor, action) VALUES ('gate', format('DELETE id=%s kind=%s', OLD.id, OLD.kind));
  RETURN OLD;
END;
$$ LANGUAGE plpgsql;
CREATE FUNCTION audit_append_only() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'audit_log is append-only (no UPDATE/DELETE)' USING ERRCODE = 'insufficient_privilege';
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER records_gate BEFORE DELETE ON records FOR EACH ROW EXECUTE FUNCTION gate_delete();
CREATE TRIGGER audit_ro BEFORE UPDATE OR DELETE ON audit_log FOR EACH ROW EXECUTE FUNCTION audit_append_only();
INSERT INTO records(kind, created_at, legal_hold, note) VALUES
 ('order', now()-interval '4 years', false, 'A expired order'),
 ('order', now()-interval '1 year', false, 'B fresh order'),
 ('payment_txn', now()-interval '9 years', false, 'C AML 10y not expired'),
 ('medical_record', now()-interval '31 years', true, 'D expired but legal hold'),
 ('medical_record', now()-interval '31 years', false, 'E expired no hold');

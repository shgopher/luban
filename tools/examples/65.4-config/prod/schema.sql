-- 可丢弃的练习库：为了每次复现输出一致，先清空再建表。
DROP TABLE IF EXISTS config_revision;
DROP TABLE IF EXISTS tenant_config;
DROP FUNCTION IF EXISTS forbid_revision_mutation();

CREATE TABLE tenant_config (
  tenant_id       text PRIMARY KEY,
  config          jsonb NOT NULL,
  config_version  int NOT NULL CHECK (config_version BETWEEN 1 AND 3),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  -- 目标版本 v3 的形状约束：应用层漏校验时，数据库仍是最后一道 fail-closed 防线。
  -- v1/v2 是历史行，按旧形状保存；只有 config_version >= 3 才检查新形状。
  CONSTRAINT tenant_config_v3_region CHECK (
    config_version < 3 OR (config ? 'region' AND config->>'region' IN ('cn','eu','us'))
  ),
  CONSTRAINT tenant_config_v3_timeout CHECK (
    config_version < 3 OR (
      config ? 'timeout_s' AND jsonb_typeof(config->'timeout_s') = 'number'
      AND (config->>'timeout_s')::numeric BETWEEN 1 AND 300
    )
  ),
  CONSTRAINT tenant_config_v3_sso CHECK (
    config_version < 3 OR (
      config ? 'sso' AND (config->>'sso') IN ('true','false')
      AND ((config->>'sso') = 'false' OR coalesce(config->>'sso_meta','') <> '')
    )
  ),
  CONSTRAINT tenant_config_v3_retention CHECK (
    config_version < 3 OR (
      config ? 'retention_days' AND jsonb_typeof(config->'retention_days') = 'number'
      AND (config->>'retention_days')::numeric BETWEEN 30 AND 365
    )
  )
);

CREATE TABLE config_revision (
  tenant_id       text NOT NULL REFERENCES tenant_config(tenant_id),
  revision        int NOT NULL,
  config          jsonb NOT NULL,
  config_version  int NOT NULL,
  actor           text NOT NULL,
  reason          text NOT NULL,
  approval_no     text NOT NULL DEFAULT '',
  created_at      timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, revision)
);

CREATE FUNCTION forbid_revision_mutation() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'config_revision 只追加，不允许 %', TG_OP;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER config_revision_append_only
BEFORE UPDATE OR DELETE ON config_revision
FOR EACH ROW EXECUTE FUNCTION forbid_revision_mutation();
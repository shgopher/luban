-- 49.4 生产版：PostgreSQL 16 + RLS 的最小可运行环境
-- 由 verify.sh 以 postgres（超级用户）执行；应用只拿 app_tenant 账号
\set ON_ERROR_STOP on

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'tenant_owner') THEN
    CREATE ROLE tenant_owner LOGIN PASSWORD 'ownerpass' NOSUPERUSER NOBYPASSRLS;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_tenant') THEN
    CREATE ROLE app_tenant LOGIN PASSWORD 'apppass' NOSUPERUSER NOBYPASSRLS;
  END IF;
END $$;

-- 角色可能已被 sql/rls.sql 建过（那次没给密码），这里统一设一次
ALTER ROLE app_tenant   PASSWORD 'apppass';
ALTER ROLE tenant_owner PASSWORD 'ownerpass';

DROP TABLE IF EXISTS orders;
CREATE TABLE orders (
  tenant_id TEXT NOT NULL,
  id        TEXT NOT NULL,
  owner     TEXT NOT NULL,
  amount    INTEGER NOT NULL,
  PRIMARY KEY (tenant_id, id)
);
ALTER TABLE orders OWNER TO tenant_owner;       -- 应用账号不是 owner
GRANT SELECT, INSERT, UPDATE, DELETE ON orders TO app_tenant;

INSERT INTO orders VALUES
  ('t-001','o-1','u-bob',   100),
  ('t-001','o-2','u-alice', 200),
  ('t-002','o-3','u-bob',   999),
  ('t-003','o-4','u-carol',  50);

ALTER TABLE orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE orders FORCE  ROW LEVEL SECURITY;   -- owner 也要受策略约束
CREATE POLICY tenant_isolation ON orders
  USING (tenant_id = current_setting('app.tenant_id', true));

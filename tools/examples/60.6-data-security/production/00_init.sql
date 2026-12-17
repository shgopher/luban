-- 60.6 生产版：PostgreSQL 16 行级安全 + 列级授权 + 脱敏视图
-- 4 行订单与原理版完全一致，方便两层对拍。
\set ON_ERROR_STOP on

CREATE ROLE app_owner LOGIN PASSWORD 'app_owner' NOSUPERUSER NOBYPASSRLS;
CREATE ROLE mask_owner NOLOGIN NOSUPERUSER NOBYPASSRLS;
CREATE ROLE admin_owner NOLOGIN NOSUPERUSER NOBYPASSRLS;
CREATE ROLE analyst LOGIN PASSWORD 'analyst' NOSUPERUSER NOBYPASSRLS;
CREATE ROLE support LOGIN PASSWORD 'support' NOSUPERUSER NOBYPASSRLS;
CREATE ROLE finance LOGIN PASSWORD 'finance' NOSUPERUSER NOBYPASSRLS;
CREATE ROLE admin_view LOGIN PASSWORD 'admin_view' NOSUPERUSER NOBYPASSRLS;

CREATE TABLE orders (
  order_id text PRIMARY KEY,
  tenant_id text NOT NULL,
  user_id text,
  amount_cents integer NOT NULL,
  phone text,
  status text,
  dt date
);
ALTER TABLE orders OWNER TO app_owner;

INSERT INTO orders VALUES
 ('o1','t1','u1',10000,'13800000001','paid','2026-10-01'),
 ('o2','t1','u2',20000,'13800000002','paid','2026-10-01'),
 ('o3','t2','u3',30000,'13900000003','paid','2026-10-02'),
 ('o4','t2','u4',40000,'13900000004','refunded','2026-10-02');

-- 1) 行级安全：租户来自会话变量 app.tenant，不来自请求参数
ALTER TABLE orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE orders FORCE ROW LEVEL SECURITY;   -- 表 owner 也必须受策略约束

CREATE POLICY tenant_isolation ON orders
  FOR SELECT TO app_owner, mask_owner, analyst, support, finance
  USING (tenant_id = current_setting('app.tenant', true));

CREATE POLICY admin_read_all ON orders
  FOR SELECT TO admin_view, admin_owner
  USING (true);

-- 2) 列级授权：直接查基表时，手机号列不在授权清单里
REVOKE ALL ON orders FROM PUBLIC;
GRANT SELECT (order_id, dt, amount_cents, status) ON orders TO analyst;
GRANT SELECT (order_id, dt, status) ON orders TO support;
GRANT SELECT (order_id, dt, amount_cents, status) ON orders TO finance;
GRANT SELECT (order_id, tenant_id, dt, amount_cents, status) ON orders TO admin_view;
GRANT SELECT ON orders TO mask_owner;  -- 只给视图 owner，应用角色拿不到
GRANT SELECT ON orders TO admin_owner;

-- 3) 动态脱敏：每个角色一个 security_barrier 视图，避免外部谓词下推绕过掩码
CREATE VIEW v_analyst WITH (security_barrier = true) AS
SELECT order_id, dt, amount_cents, status,
       substr(phone,1,3) || '****' || substr(phone,8,4) AS phone
FROM orders;

CREATE VIEW v_support WITH (security_barrier = true) AS
SELECT order_id, dt, status,
       '*******' || substr(phone,8,4) AS phone
FROM orders;

CREATE VIEW v_finance WITH (security_barrier = true) AS
SELECT order_id, dt, amount_cents, status,
       NULL::text AS phone
FROM orders;

CREATE VIEW v_admin WITH (security_barrier = true) AS
SELECT order_id, tenant_id, dt, amount_cents, status,
       substr(phone,1,3) || '****' || substr(phone,8,4) AS phone
FROM orders;

ALTER VIEW v_analyst OWNER TO mask_owner;
ALTER VIEW v_support OWNER TO mask_owner;
ALTER VIEW v_finance OWNER TO mask_owner;
ALTER VIEW v_admin OWNER TO admin_owner;

GRANT SELECT ON v_analyst TO analyst;
GRANT SELECT ON v_support TO support;
GRANT SELECT ON v_finance TO finance;
GRANT SELECT ON v_admin TO admin_view;
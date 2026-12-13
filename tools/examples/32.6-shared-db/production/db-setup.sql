-- 在已有数据库 lab322 里准备“共享库”场景；只创建 s326_ 前缀对象，不删改既有数据。
CREATE SCHEMA IF NOT EXISTS s326_sales;
CREATE SCHEMA IF NOT EXISTS s326_identity;

CREATE TABLE IF NOT EXISTS s326_sales.orders (
    id         bigint PRIMARY KEY,
    buyer_id   bigint NOT NULL,
    buyer_name text
);
CREATE TABLE IF NOT EXISTS s326_identity.users (
    id   bigint PRIMARY KEY,
    name text NOT NULL
);

INSERT INTO s326_sales.orders (id, buyer_id, buyer_name) VALUES (1001, 42, '林小满')
ON CONFLICT (id) DO NOTHING;
INSERT INTO s326_identity.users (id, name) VALUES (42, '林小满')
ON CONFLICT (id) DO NOTHING;

-- 两个演示角色：shared 能读两边（反模式），limited 只能读订单 schema（边界）。
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'o326_shared') THEN
        CREATE ROLE o326_shared LOGIN PASSWORD 'lab326demo';
    END IF;
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'o326_limited') THEN
        CREATE ROLE o326_limited LOGIN PASSWORD 'lab326demo';
    END IF;
END
$$;

GRANT USAGE ON SCHEMA s326_sales, s326_identity TO o326_shared;
GRANT SELECT ON ALL TABLES IN SCHEMA s326_sales, s326_identity TO o326_shared;
GRANT USAGE ON SCHEMA s326_sales TO o326_limited;
GRANT SELECT ON ALL TABLES IN SCHEMA s326_sales TO o326_limited;

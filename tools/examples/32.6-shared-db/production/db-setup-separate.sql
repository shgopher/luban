-- 在另一个数据库 lab326_users 里准备用户表，用于演示“拆库后 JOIN 直接不可用”。
-- 只创建 s326_ 前缀对象，不删改既有数据。
CREATE SCHEMA IF NOT EXISTS s326_identity;
CREATE TABLE IF NOT EXISTS s326_identity.users (
    id   bigint PRIMARY KEY,
    name text NOT NULL
);
INSERT INTO s326_identity.users (id, name) VALUES (42, '林小满')
ON CONFLICT (id) DO NOTHING;

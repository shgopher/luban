-- 起：先在库里打开 vector 这个扩展。pgvector 不是 Postgres 自带功能，
-- 它的类型、运算符、索引方法都靠这个扩展注册进来。
CREATE EXTENSION IF NOT EXISTS vector;

-- 看它装成了哪个版本（写进 README，出问题先对版本）
SELECT extname, extversion FROM pg_extension WHERE extname = 'vector';

-- 看它给 SQL 添了哪些类型
\dT+ vector

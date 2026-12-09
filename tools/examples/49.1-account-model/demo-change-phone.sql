-- 换手机号：只动 identity，uid 不动。
-- 运行：sqlite3 acct.db < demo-change-phone.sql（依赖 schema.sql + seed.sql）
PRAGMA foreign_keys = ON;

-- 改绑前：01H8A 名下的手机号（在用）
SELECT uid, value, verified, released_at FROM identity
WHERE uid = '01H8A000000000000000000A' ORDER BY id;

-- 改绑：旧号退役（不物理删），新号待验证
UPDATE identity SET released_at = '2026-01-19T10:00:00Z'
WHERE uid = '01H8A000000000000000000A' AND value = '+8613800000001';
INSERT INTO identity (uid, type, value, verified, created_at)
VALUES ('01H8A000000000000000000A', 'phone', '+8613800000008', 0, '2026-01-19T10:00:00Z');

-- 改绑后：旧号退役、新号待验证，历史行都在，uid 一个都没变
SELECT uid, value, verified, released_at FROM identity
WHERE uid = '01H8A000000000000000000A' ORDER BY id;

SELECT uid, status, last_login_at FROM account
WHERE uid = '01H8A000000000000000000A';

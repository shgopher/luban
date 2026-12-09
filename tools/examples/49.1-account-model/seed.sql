-- 49.1 对账用的样本数据
-- 覆盖四种需要被审计抓出来的形态：离职仍有活凭证、无凭证的待激活账号、
-- 手机号已回收的历史标识、长期未登录的活跃账号。

INSERT INTO account (uid, kind, status, created_at, last_login_at, deleted_at) VALUES
  ('01H8A000000000000000000A', 'staff',    'active',   '2024-03-01T09:00:00Z', '2026-01-19T10:22:00Z', NULL),
  ('01H8B000000000000000000B', 'staff',    'disabled', '2023-07-10T09:00:00Z', '2025-11-30T18:41:00Z', NULL),
  ('01H8C000000000000000000C', 'consumer', 'deleted',  '2024-05-06T12:00:00Z', '2025-09-01T08:03:00Z', '2025-12-02T03:11:00Z'),
  ('01H8D000000000000000000D', 'consumer', 'pending',  '2026-01-05T07:30:00Z', NULL,                   NULL),
  ('01H8E000000000000000000E', 'consumer', 'active',   '2024-02-11T15:00:00Z', '2025-08-15T21:09:00Z', NULL),
  -- 01H8F：HR 里查无此人的员工账号（对账 ⑤ 抓它；来源通常是手工开户）
  ('01H8F000000000000000000F', 'staff',    'active',   '2024-08-01T09:00:00Z', '2026-01-10T09:00:00Z', NULL);

-- 01H8A：正常员工，用户名 + 邮箱 + 手机号都能登录
INSERT INTO identity (uid, type, value, verified, verified_at, released_at, created_at) VALUES
  ('01H8A000000000000000000A', 'username', 'alice',             1, '2024-03-01T09:02:00Z', NULL, '2024-03-01T09:00:00Z'),
  ('01H8A000000000000000000A', 'email',    'alice@example.com', 1, '2024-03-01T09:05:00Z', NULL, '2024-03-01T09:00:00Z'),
  ('01H8A000000000000000000A', 'phone',    '+8613800000001',    1, '2024-03-01T09:06:00Z', NULL, '2024-03-01T09:00:00Z');

-- 01H8B：离职员工。管理员只吊销了密码，Passkey 忘了吊销（对账 ① 抓它）
INSERT INTO identity (uid, type, value, verified, verified_at, released_at, created_at) VALUES
  ('01H8B000000000000000000B', 'username', 'bob',               1, '2023-07-10T09:02:00Z', NULL, '2023-07-10T09:00:00Z'),
  ('01H8B000000000000000000B', 'email',    'bob@example.com',   1, '2023-07-10T09:05:00Z', NULL, '2023-07-10T09:00:00Z');

-- 01H8C：已注销用户；手机号已回收（released_at 非空），凭证全部吊销
INSERT INTO identity (uid, type, value, verified, verified_at, released_at, created_at) VALUES
  ('01H8C000000000000000000C', 'phone',    '+8613800000003',    1, '2024-05-06T12:03:00Z', '2025-12-02T03:11:00Z', '2024-05-06T12:00:00Z');

-- 01H8D：注册到一半，只填了手机号、没设密码（对账 ②③ 抓它）
INSERT INTO identity (uid, type, value, verified, verified_at, released_at, created_at) VALUES
  ('01H8D000000000000000000D', 'phone',    '+8613800000004',    0, NULL,                   NULL, '2026-01-05T07:30:00Z');

-- 01H8E：换过手机号的活跃用户；旧号已回收，新号在用
INSERT INTO identity (uid, type, value, verified, verified_at, released_at, created_at) VALUES
  ('01H8E000000000000000000E', 'phone',    '+8613800000005',    1, '2024-02-11T15:03:00Z', '2025-12-01T10:00:00Z', '2024-02-11T15:00:00Z'),
  ('01H8E000000000000000000E', 'phone',    '+8613800000006',    1, '2025-12-01T10:02:00Z', NULL,                   '2025-12-01T10:00:00Z');

-- 01H8F：手工开的员工账号，有邮箱 + 密码，但 HR 花名册里没有这个人
INSERT INTO identity (uid, type, value, verified, verified_at, released_at, created_at) VALUES
  ('01H8F000000000000000000F', 'email',    'frank@example.com', 1, '2024-08-01T09:02:00Z', NULL, '2024-08-01T09:00:00Z');

INSERT INTO credential (uid, type, secret, created_at, expires, revoked, revoked_at) VALUES
  ('01H8A000000000000000000A', 'password', 'argon2id$v=19$m=65536,t=3,p=4$alice', '2024-03-01T09:10:00Z', NULL, 0, NULL),
  ('01H8A000000000000000000A', 'passkey',  'pk$alice$cred-1',                     '2025-06-02T11:00:00Z', NULL, 0, NULL),
  -- bob 离职：密码吊销了，Passkey 没吊销
  ('01H8B000000000000000000B', 'password', 'argon2id$v=19$m=65536,t=3,p=4$bob',   '2023-07-10T09:10:00Z', NULL, 1, '2025-12-31T09:00:00Z'),
  ('01H8B000000000000000000B', 'passkey',  'pk$bob$cred-2',                       '2024-01-15T10:00:00Z', NULL, 0, NULL),
  -- 已注销用户：凭证已吊销，且不会有新的
  ('01H8C000000000000000000C', 'password', 'argon2id$v=19$m=65536,t=3,p=4$carol', '2024-05-06T12:10:00Z', NULL, 1, '2025-12-02T03:11:00Z'),
  ('01H8E000000000000000000E', 'password', 'argon2id$v=19$m=65536,t=3,p=4$erin',  '2024-02-11T15:10:00Z', NULL, 0, NULL),
  ('01H8F000000000000000000F', 'password', 'argon2id$v=19$m=65536,t=3,p=4$frank', '2024-08-01T09:10:00Z', NULL, 0, NULL);

-- HR 花名册快照：bob 已离职；dave 已入职但账号还没开
INSERT INTO hr_roster (emp_no, uid, status, updated_at) VALUES
  ('E001', '01H8A000000000000000000A', 'active', '2026-01-20T02:00:00Z'),
  ('E002', '01H8B000000000000000000B', 'left',   '2026-01-20T02:00:00Z'),
  ('E003', NULL,                       'active', '2026-01-20T02:00:00Z');

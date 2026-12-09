-- 49.1 日常对账查询：每天跑、每天报警
-- 对账日固定为 2026-01-20，便于复现；生产中把字面量换成 date('now')。
PRAGMA foreign_keys = ON;

.print '① 已离职/禁用但仍有未吊销凭证（最高危）'
SELECT a.uid, a.kind, a.status, COUNT(c.id) AS live_cred
FROM account a JOIN credential c ON c.uid = a.uid
WHERE a.status IN ('disabled','deleted') AND c.revoked = 0
GROUP BY a.uid, a.kind, a.status
ORDER BY a.uid;

.print '② 有在用标识但没有任何有效凭证（登录不了，通常是同步残缺）'
SELECT a.uid, a.status, GROUP_CONCAT(i.type) AS ids
FROM account a
JOIN identity i ON i.uid = a.uid AND i.released_at IS NULL
LEFT JOIN credential c ON c.uid = a.uid AND c.revoked = 0
WHERE c.id IS NULL AND a.status <> 'deleted'
GROUP BY a.uid, a.status
ORDER BY a.uid;

.print '③ pending 超过 7 天未激活（僵尸账号，也是撞库的温床）'
SELECT uid, created_at,
       CAST(julianday('2026-01-20') - julianday(created_at) AS INTEGER) AS pending_days
FROM account
WHERE status = 'pending'
  AND julianday('2026-01-20') - julianday(created_at) > 7
ORDER BY uid;

.print '④ active 但 90 天没登录（僵尸账号）'
SELECT uid, last_login_at,
       CAST(julianday('2026-01-20') - julianday(last_login_at) AS INTEGER) AS idle_days
FROM account
WHERE status = 'active'
  AND last_login_at IS NOT NULL
  AND julianday('2026-01-20') - julianday(last_login_at) > 90
ORDER BY uid;

.print '⑤ 孤儿员工账号：HR 花名册里没有，或已离职但账号还活着'
SELECT a.uid, a.status
FROM account a
LEFT JOIN hr_roster r ON r.uid = a.uid
WHERE a.kind = 'staff'
  AND a.status IN ('active','locked')
  AND (r.uid IS NULL OR r.status = 'left')
ORDER BY a.uid;

.print '⑥ 漏开户：HR 里在职，账号库却没有（新人第一天上不了班）'
SELECT r.emp_no, r.status
FROM hr_roster r
LEFT JOIN account a ON a.uid = r.uid
WHERE r.status = 'active' AND a.uid IS NULL
ORDER BY r.emp_no;

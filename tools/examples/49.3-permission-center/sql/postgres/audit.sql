-- 49.3 六项治理查询：PostgreSQL 方言版
-- 与 ../audit.sql 的六项一一对应。两处写法必须改：
--   ① ③ 的 HAVING 不能用 SELECT 里的别名（PG 报 42703 column "hits_90d" does not exist），
--      要重复写聚合表达式；SQLite 和 MySQL 都允许 HAVING 引用别名。
--   ② ④ 的聚合 FILTER 子句 PG 支持（SQLite 3.30+ 也支持，MySQL 不支持）。

-- ① 矩阵：人读的形态，由样式表生成，不手写
SELECT '① 权限矩阵（t-001）' AS item;
SELECT r.id AS role, p.code, rp.scope
FROM role_permission rp
JOIN role r ON r.id = rp.role_id
JOIN permission p ON p.code = rp.code
ORDER BY r.id, p.code;

-- ② 过度授权：高危动作给了“部门及以上”的范围
SELECT '② 高危动作给了部门级及以上' AS item;
SELECT rp.role_id, rp.code, p.risk_level, rp.scope
FROM role_permission rp
JOIN permission p ON p.code = rp.code
WHERE p.risk_level >= 2 AND rp.scope IN ('dept', 'dept_sub', 'tenant', 'global')
ORDER BY p.risk_level DESC, rp.role_id;

-- ③ 90 天未使用：策略存在，但判定路径从没命中过（本示例以 2026-11-30 为“今天”）
SELECT '③ 90 天内从未命中的 (role, code)' AS item;
SELECT rp.role_id, rp.code, COALESCE(SUM(h.hits), 0) AS hits_90d
FROM role_permission rp
LEFT JOIN permission_hit h
  ON h.role_id = rp.role_id AND h.code = rp.code
 AND h.day >= '2026-09-01' AND h.day <= '2026-11-30'
GROUP BY rp.role_id, rp.code
HAVING COALESCE(SUM(h.hits), 0) = 0      -- 不能写 HAVING hits_90d = 0
ORDER BY rp.role_id, rp.code;

-- ④ 永久授权：expire_at 为空的占比，IGA 里最该先收的一类
SELECT '④ 永久授权' AS item;
SELECT COUNT(*) FILTER (WHERE expire_at IS NULL) AS forever,
       COUNT(*) AS total,
       ROUND(100.0 * COUNT(*) FILTER (WHERE expire_at IS NULL) / COUNT(*), 1) AS pct
FROM user_role;

-- ⑤ 跨租户错配：user_role 的租户和账号所在租户不一致 = 越权入口
SELECT '⑤ 跨租户错配' AS item;
SELECT ur.uid, ur.role_id, ur.tenant_id AS grant_tenant, a.tenant_id AS account_tenant
FROM user_role ur JOIN account a ON a.uid = ur.uid
WHERE ur.tenant_id <> a.tenant_id;

-- ⑥ 部门闭包：dept_sub 判定要能一次查出所有下级，不能递归查树
SELECT '⑥ d-east 的下级闭包' AS item;
SELECT descendant, depth FROM dept_closure
WHERE ancestor = 'd-east' ORDER BY depth, descendant;

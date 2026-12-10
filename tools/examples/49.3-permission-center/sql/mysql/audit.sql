-- 49.3 六项治理查询：MySQL 方言版
-- 与 ../audit.sql 的六项一一对应。唯一的语义差异在第 ④ 项：
-- MySQL 没有聚合 FILTER 子句（COUNT(*) FILTER (WHERE ...) 直接 1064），
-- 只能写成 SUM(expire_at IS NULL) 或 COUNT(IF(...,1,NULL))。
-- 表头用 mysql 客户端的 -t 输出，不依赖 .mode 这类 SQLite 点命令。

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
HAVING hits_90d = 0
ORDER BY rp.role_id, rp.code;

-- ④ 永久授权：expire_at 为空的占比，IGA 里最该先收的一类
--    SQLite/PostgreSQL: COUNT(*) FILTER (WHERE expire_at IS NULL)
--    MySQL 没有 FILTER，用布尔求和代替
SELECT '④ 永久授权' AS item;
SELECT SUM(expire_at IS NULL) AS forever,
       COUNT(*) AS total,
       ROUND(100.0 * SUM(expire_at IS NULL) / COUNT(*), 1) AS pct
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

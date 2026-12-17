.headers on
.mode column

-- 1) 依赖顺序：被依赖项必须排在更早的波次
SELECT '依赖顺序违例' AS check_name, COUNT(*) AS violations
FROM deps d
JOIN items i ON i.id = d.item_id
JOIN items p ON p.id = d.dep_id
WHERE p.wave_no >= i.wave_no;

-- 2) 波次容量：每波投入不超过容量
SELECT '容量超标波次' AS check_name, COUNT(*) AS violations
FROM (
  SELECT w.wave_no
  FROM waves w
  LEFT JOIN items i ON i.wave_no = w.wave_no
  GROUP BY w.wave_no
  HAVING COALESCE(SUM(i.effort), 0) > w.capacity
);

-- 3) 依赖环 / 不可达项：从没有依赖的项出发最多走 20 层
WITH RECURSIVE reach(id, depth) AS (
  SELECT id, 1 FROM items
  WHERE id NOT IN (SELECT item_id FROM deps)
  UNION ALL
  SELECT d.item_id, r.depth + 1
  FROM deps d
  JOIN reach r ON d.dep_id = r.id
  WHERE r.depth < 20
), covered AS (
  SELECT DISTINCT id FROM reach
)
SELECT '成环或不可达项' AS check_name, COUNT(*) AS violations
FROM items
WHERE id NOT IN (SELECT id FROM covered);
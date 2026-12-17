.headers on
.mode column

SELECT w.wave_no,
       w.status,
       COALESCE(SUM(CASE WHEN e.met = 1 THEN 1 ELSE 0 END), 0) AS met,
       COUNT(e.wave_no) AS total,
       CASE
         WHEN w.status = 'done' THEN '已完成'
         WHEN w.status = 'rolled_back' THEN '已回退'
         WHEN w.wave_no > 1
              AND (SELECT status FROM waves WHERE wave_no = w.wave_no - 1) <> 'done'
              THEN '阻塞：上一波未完成'
         WHEN COALESCE(SUM(e.met), 0) = COUNT(e.wave_no) THEN '可完成 / 可开下一波'
         WHEN w.status = 'active' THEN '进行中：退出标准未全达标'
         ELSE '待开始：退出标准未全达标'
       END AS gate
FROM waves w
LEFT JOIN exit_criteria e ON e.wave_no = w.wave_no
GROUP BY w.wave_no
ORDER BY w.wave_no;

SELECT wave_no, dim, target, actual, met
FROM exit_criteria
WHERE wave_no = 1
ORDER BY dim;
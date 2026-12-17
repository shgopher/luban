.headers on
.mode column

SELECT w.wave_no,
       w.status,
       COALESCE(SUM(i.effort), 0) AS used,
       w.capacity,
       CASE WHEN COALESCE(SUM(i.effort), 0) <= w.capacity
            THEN 'OK' ELSE '超容量' END AS cap_check
FROM waves w
LEFT JOIN items i ON i.wave_no = w.wave_no
GROUP BY w.wave_no
ORDER BY w.wave_no;

SELECT i.wave_no, i.id, i.name, i.effort, i.value,
       COALESCE(GROUP_CONCAT(d.dep_id, ','), '-') AS deps
FROM items i
LEFT JOIN deps d ON d.item_id = i.id
GROUP BY i.id
ORDER BY i.wave_no, i.value DESC, i.effort, i.id;
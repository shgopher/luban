INSERT INTO dim.dim_user
SELECT d.user_id AS user_id,
       d.city    AS city,
       d.level   AS level,
       CASE WHEN d.register_dt >= '2026-01-01' THEN 1 ELSE 0 END AS is_new
FROM dwd.dwd_users d;

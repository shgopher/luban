INSERT INTO dwd.dwd_users
SELECT u.user_id        AS user_id,
       u.city           AS city,
       u.level          AS level,
       substr(u.created_at, 1, 10) AS register_dt
FROM ods.ods_users u;

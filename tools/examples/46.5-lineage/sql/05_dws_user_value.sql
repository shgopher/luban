INSERT INTO dws.dws_user_value
SELECT d.user_id          AS user_id,
       SUM(d.net_amount)  AS ltv
FROM dwd.dwd_orders d
GROUP BY d.user_id;

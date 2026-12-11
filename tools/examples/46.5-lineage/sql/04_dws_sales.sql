-- CTE + join + 聚合：列级血缘要穿过 CTE、聚合函数、join
WITH base AS (
  SELECT d.dt      AS dt,
         u.city    AS city,
         d.gmv     AS gmv,
         d.net_amount AS net_amount,
         d.order_id AS order_id
  FROM dwd.dwd_orders d
  JOIN dim.dim_user u ON d.user_id = u.user_id
)
INSERT INTO dws.dws_sales
SELECT dt                    AS dt,
       city                  AS city,
       SUM(gmv)              AS gmv,
       SUM(net_amount)       AS net_gmv,
       COUNT(DISTINCT order_id) AS order_cnt
FROM base
GROUP BY dt, city;

-- 财务口径的日报：GMV 用含退款前的 dws_sales.gmv
INSERT INTO ads.ads_report
SELECT s.dt            AS dt,
       s.gmv           AS gmv,
       s.net_gmv       AS net_gmv,
       v.uv            AS uv,
       s.gmv / v.uv    AS arpu
FROM dws.dws_sales s
JOIN (SELECT dt, COUNT(DISTINCT user_id) AS uv
      FROM dwd.dwd_orders
      GROUP BY dt) v
ON s.dt = v.dt;

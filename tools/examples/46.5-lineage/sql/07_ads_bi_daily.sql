-- 运营口径的日报：列名也叫 gmv，但取的是扣完退款后的 net_gmv
INSERT INTO ads.ads_bi_daily
SELECT s.dt             AS dt,
       s.net_gmv        AS gmv,
       s.order_cnt      AS order_cnt
FROM dws.dws_sales s;

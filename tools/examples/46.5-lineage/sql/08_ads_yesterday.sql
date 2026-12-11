-- 临时报表：只跑昨天的数，写的时候图省事用了 SELECT *
INSERT INTO ads.ads_yesterday
SELECT *
FROM dwd.dwd_orders
WHERE dt = '2026-12-10';

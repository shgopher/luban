-- ODS 订单表进入 DWD：金额字段在这里被改名并派生
INSERT INTO dwd.dwd_orders
SELECT o.order_id              AS order_id,
       o.user_id               AS user_id,
       o.amount                AS gmv,
       o.amount - o.refund_amount AS net_amount,
       o.status                AS status,
       substr(o.created_at, 1, 10) AS dt
FROM ods.ods_orders o
WHERE o.status <> 'cancelled';

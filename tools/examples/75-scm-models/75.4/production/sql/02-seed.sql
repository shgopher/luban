-- 三票运单：
-- w1：60 小时前下单，6h 揽收、30h 到分拨 —— 当前在分拨，已走 36h
-- w2：10 小时前下单，2h 揽收 —— 当前已揽收
-- w3：120 小时前下单，4h 揽收，之后 116h 没有任何新扫描 —— 轨迹超时异常
INSERT INTO waybill (waybill_no, created_at, origin, dest, carrier, promised_hours)
SELECT 'w1', as_of - interval '60 hours',  '上海', '武汉', '承运商A', 96 FROM clock
UNION ALL
SELECT 'w2', as_of - interval '10 hours',  '上海', '成都', '承运商B', 96 FROM clock
UNION ALL
SELECT 'w3', as_of - interval '120 hours', '广州', '西安', '承运商A', 96 FROM clock;

INSERT INTO track_event (waybill_no, event_type, occurred_at, location)
SELECT 'w1', '揽收',   as_of - interval '54 hours',  '上海仓'    FROM clock
UNION ALL SELECT 'w1', '到分拨', as_of - interval '24 hours',  '武汉分拨'  FROM clock
UNION ALL SELECT 'w2', '揽收',   as_of - interval '8 hours',   '上海仓'    FROM clock
UNION ALL SELECT 'w3', '揽收',   as_of - interval '116 hours', '广州仓'    FROM clock;
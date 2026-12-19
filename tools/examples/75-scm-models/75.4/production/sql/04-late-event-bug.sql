-- 断网续传：w1 的“发车”扫描发生在 30 小时前（晚于 54h 前的揽收、早于 24h 前的到分拨），
-- 但车载终端刚刚才补传，所以它的 event_id 反而是最大的（5）。
INSERT INTO track_event (waybill_no, event_type, occurred_at, location)
SELECT 'w1', '发车', as_of - interval '30 hours', '上海场站' FROM clock;

-- 错误口径：把 event_id 最大当成“最新状态”，把上报顺序当成了发生顺序
SELECT '按 event_id 取最新' AS 口径,
       e.event_type AS 当前状态,
       ROUND((EXTRACT(EPOCH FROM (c.as_of - e.occurred_at)) / 3600)::numeric) AS 距今小时
FROM track_event e, clock c
WHERE e.waybill_no = 'w1' AND NOT e.voided
ORDER BY e.event_id DESC
LIMIT 1;

-- 正确口径：按 occurred_at 取最新事件
SELECT '按 occurred_at 取最新' AS 口径,
       e.event_type AS 当前状态,
       ROUND((EXTRACT(EPOCH FROM (c.as_of - e.occurred_at)) / 3600)::numeric) AS 距今小时
FROM track_event e, clock c
WHERE e.waybill_no = 'w1' AND NOT e.voided
ORDER BY e.occurred_at DESC
LIMIT 1;
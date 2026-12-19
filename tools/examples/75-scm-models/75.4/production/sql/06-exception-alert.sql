-- 异常判据：距最近一次有效扫描超过 48 小时 → 轨迹超时，ETA 不可信
SELECT w.waybill_no,
       e.eta_hours,
       ROUND((EXTRACT(EPOCH FROM (c.as_of - v.last_scan_at)) / 3600)::numeric) AS 距上次扫描小时,
       CASE WHEN EXTRACT(EPOCH FROM (c.as_of - v.last_scan_at)) / 3600 > 48
            THEN '异常：轨迹超时，ETA 不可信'
            ELSE '正常' END AS 判定
FROM waybill w
JOIN clock c ON true
JOIN v_waybill_eta v ON v.waybill_no = w.waybill_no
JOIN eta_current e ON e.waybill_no = w.waybill_no
ORDER BY w.waybill_no;
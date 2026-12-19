-- 模拟一次错扫：w1 的“签收”扫描本应属于另一票，却挂到了 w1，发生时间 1 小时前
INSERT INTO track_event (waybill_no, event_type, occurred_at, location)
SELECT 'w1', '签收', as_of - interval '1 hour', '武汉' FROM clock;

-- 同一事务里重算 w1 的 ETA（先删后写）
BEGIN;
DELETE FROM eta_current WHERE waybill_no = 'w1';
INSERT INTO eta_current (waybill_no, eta_hours, basis)
SELECT waybill_no, ROUND(eta_hours, 1), basis FROM v_waybill_eta WHERE waybill_no = 'w1';
COMMIT;

SELECT waybill_no, eta_hours, basis FROM eta_current WHERE waybill_no = 'w1';
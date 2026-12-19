-- 按发生时间重算全量 ETA：w1 仍按已完成的揽收 6h + 干线 30h 计算，发车迟到不影响结果
BEGIN;
DELETE FROM eta_current;
INSERT INTO eta_current (waybill_no, eta_hours, basis)
SELECT waybill_no, ROUND(eta_hours, 1), basis FROM v_waybill_eta;
COMMIT;

SELECT waybill_no, eta_hours, basis FROM eta_current ORDER BY waybill_no;
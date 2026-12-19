-- 可退：错扫事件不物理删除，置 voided=true 留痕；再重算 ETA 回到错扫前
UPDATE track_event
SET voided = true
WHERE waybill_no = 'w1' AND event_type = '签收' AND NOT voided;

BEGIN;
DELETE FROM eta_current WHERE waybill_no = 'w1';
INSERT INTO eta_current (waybill_no, eta_hours, basis)
SELECT waybill_no, ROUND(eta_hours, 1), basis FROM v_waybill_eta WHERE waybill_no = 'w1';
COMMIT;

SELECT waybill_no, eta_hours, basis FROM eta_current WHERE waybill_no = 'w1';
SELECT count(*) FILTER (WHERE voided) AS 已作废事件数
FROM track_event WHERE waybill_no = 'w1';
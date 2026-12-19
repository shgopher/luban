-- 初始 ETA：全量重算放进一个事务，先删后写，重复执行结果不变（幂等）
BEGIN;
DELETE FROM eta_current;
INSERT INTO eta_current (waybill_no, eta_hours, basis)
SELECT waybill_no, ROUND(eta_hours, 1), basis FROM v_waybill_eta;
COMMIT;

SELECT e.waybill_no,
       e.eta_hours,
       e.basis,
       w.promised_hours,
       CASE WHEN e.eta_hours <= w.promised_hours THEN '可兑现' ELSE '超承诺' END AS 承诺校验
FROM eta_current e
JOIN waybill w USING (waybill_no)
ORDER BY e.waybill_no;
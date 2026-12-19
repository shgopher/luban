\set ON_ERROR_STOP off
-- 失败路径：ETA 写负值触发 CHECK (eta_hours > 0)，整笔事务回滚，旧快照保留
BEGIN;
UPDATE eta_current SET eta_hours = -5 WHERE waybill_no = 'w2';
COMMIT;

SELECT waybill_no, eta_hours, basis FROM eta_current WHERE waybill_no = 'w2';
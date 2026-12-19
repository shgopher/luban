-- 对账：每条退货单的质检回收与台账净回收必须一致
SELECT i.return_id, i.grade, i.recovery_cents AS inspection_recovery,
       coalesce(sum(l.amount_cents) FILTER (WHERE l.kind IN ('recovery','reversal')), 0) AS ledger_recovery
FROM inspection i
LEFT JOIN ledger l ON l.return_id = i.return_id
GROUP BY i.return_id, i.grade, i.recovery_cents
ORDER BY i.return_id;

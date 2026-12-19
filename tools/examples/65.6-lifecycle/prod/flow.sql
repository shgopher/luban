\set ON_ERROR_STOP off
\echo '== 甲租户 t-001：申请幂等 → 审核 → 开通失败补偿 → 重试 → 试用 → 转付费 =='
SELECT apply_tenant('req-001', '甲公司', '2026-01-01T09:00:00Z');
SELECT apply_tenant('req-001', '甲公司', '2026-01-01T09:05:00Z');
SELECT transition_tenant('t-001', 'approve', '2026-01-02T09:00:00Z', 'sales-approver');
SELECT provision_tenant('t-001', 3, '2026-01-03T09:00:00Z');
\echo '  -- 失败后的开通步骤台账（前三步：1/2 补偿，3 失败）--'
SELECT format('    step %s %s status=%s', step_no, step_name, status)
FROM provisioning_step WHERE tenant_id = 't-001' ORDER BY step_no;
SELECT provision_tenant('t-001', 0, '2026-01-04T09:00:00Z');
SELECT transition_tenant('t-001', 'pay', '2026-01-10T09:00:00Z', 'billing');
SELECT transition_tenant('t-001', 'overdue', '2026-03-01T09:00:00Z', 'dunning');
SELECT transition_tenant('t-001', 'pay', '2026-03-03T09:00:00Z', 'billing');

\echo '== 乙租户 t-002：试用到期未付费 → 停服（保留数据）→ 续费恢复 =='
SELECT apply_tenant('req-002', '乙公司', '2026-01-05T09:00:00Z');
SELECT transition_tenant('t-002', 'approve', '2026-01-06T09:00:00Z', 'sales-approver');
SELECT provision_tenant('t-002', 0, '2026-01-07T09:00:00Z');
SELECT transition_tenant('t-002', 'trial_expired', '2026-01-22T00:00:00Z', 'scheduler');
SELECT transition_tenant('t-002', 'pay', '2026-01-25T09:00:00Z', 'billing');

\echo '== 乙租户注销：冷静期、导出交接、不可逆 =='
SELECT transition_tenant('t-002', 'cancel', '2026-02-01T09:00:00Z', 'customer');
SELECT transition_tenant('t-002', 'cancel_withdraw', '2026-02-10T09:00:00Z', 'customer');
SELECT transition_tenant('t-002', 'cancel', '2026-02-20T09:00:00Z', 'customer');
SELECT transition_tenant('t-002', 'close_confirmed', '2026-03-10T09:00:00Z', 'compliance');
SELECT transition_tenant('t-002', 'close_confirmed', '2026-03-23T09:00:00Z', 'compliance');
SELECT deliver_export('t-002', 12347, 'bd27f1b3a9c4e6f0817d2a5b3c4e5f60718293a4b5c6d7e8f9012345678abcde', '2026-03-24T09:00:00Z');
SELECT transition_tenant('t-002', 'close_confirmed', '2026-03-24T10:00:00Z', 'compliance');
SELECT transition_tenant('t-002', 'pay', '2026-03-25T09:00:00Z', 'billing');
SELECT transition_tenant('t-002', 'purge_due', '2026-03-25T09:00:00Z', 'scheduler');
SELECT transition_tenant('t-002', 'purge_due', '2031-03-25T09:00:00Z', 'scheduler');

\echo '== 租户最终状态 =='
SELECT format('  %s %s state=%s trial_ends=%s closing_ends=%s closed_at=%s',
  tenant_id, name, state, COALESCE(trial_ends_at::text, '-'),
  COALESCE(closing_ends_at::text, '-'), COALESCE(closed_at::text, '-'))
FROM tenant ORDER BY tenant_id;

\echo '== 状态迁移台账（每条都是 append-only 证据）=='
SELECT format('  %s %s %s -> %s [%s] by %s', at::date, tenant_id, COALESCE(from_state, '-'), to_state, event, operator)
FROM tenant_event ORDER BY id;
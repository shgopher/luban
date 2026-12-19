\set ON_ERROR_STOP off
\echo '== 1) 批量导入 5 行（含批内重复与非法序列号）=='
SELECT import_device('D-1001', 'door-lock',   '2026-01-10T09:00:00Z');
SELECT import_device('D-1002', 'temp-sensor', '2026-01-10T09:00:00Z');
SELECT import_device('D-1003', 'temp-sensor', '2026-01-10T09:00:00Z');
SELECT import_device('D-1003', 'temp-sensor', '2026-01-10T09:00:00Z');
SELECT import_device('D-1001', 'door-lock',   '2026-01-10T09:00:00Z');
SELECT import_device('bad-serial', 'temp-sensor', '2026-01-10T09:00:00Z');
\echo '  -- 导入后：registered=3 --'
SELECT format('  %s state=%s', serial, state) FROM device ORDER BY serial;

\echo '== 2) 激活：错码拒绝、重复请求幂等 =='
SELECT activate_device('D-1001', 'AC-9999-0000', 'act-wrong', '2026-02-01T09:00:00Z');
SELECT activate_device('D-1001', 'AC-1001-9f2a', 'act-1', '2026-02-01T09:00:00Z');
SELECT activate_device('D-1001', 'AC-1001-9f2a', 'act-1', '2026-02-01T09:00:00Z');
SELECT activate_device('D-1002', 'AC-1002-9f2a', 'act-2', '2026-02-02T09:00:00Z');

\echo '== 3) 绑定与转责任人 =='
SELECT bind_device('D-1001', '老周', '华东-3号楼', '2026-02-03T09:00:00Z');
SELECT bind_device('D-1001', '老周', '华东-3号楼', '2026-02-03T09:00:00Z');
SELECT bind_device('D-1002', '阿敏', '华东-4号楼', '2026-02-03T09:00:00Z');
SELECT transfer_device('D-1001', '小李', '2026-03-01T09:00:00Z');

\echo '== 4) D-1001 退役 → 不能激活 → 重新投用（保留期取消）=='
SELECT retire_device('D-1001', '门禁故障停用', '2026-06-01T09:00:00Z', '老周');
SELECT activate_device('D-1001', 'AC-1001-9f2a', 'act-again', '2026-06-05T09:00:00Z');
SELECT bind_device('D-1001', '小张', '华北-1号楼', '2026-06-10T09:00:00Z');

\echo '== 5) D-1002 退役 → 保留期内拒绝清数据 → 报废 → 期满清数据（台账保留）=='
INSERT INTO telemetry(serial, day, rows) VALUES ('D-1002', '2026-06-15', 1234567);
SELECT retire_device('D-1002', '设备老化', '2026-06-15T09:00:00Z', '阿敏');
SELECT purge_data('D-1002', '2026-07-01T09:00:00Z');
SELECT scrap_device('D-1002', '报废回收', '2026-07-02T09:00:00Z', '阿敏');
SELECT bind_device('D-1002', '任何人', '任何位置', '2026-07-03T09:00:00Z');
SELECT activate_device('D-1002', 'AC-1002-9f2a', 'act-3', '2026-07-03T09:00:00Z');
SELECT purge_data('D-1002', '2026-12-13T09:00:00Z');

\echo '== 6) 最终状态 =='
SELECT format('  %s state=%s owner=%s site=%s purged_rows=%s',
  serial, state, COALESCE(owner_name,'-'), COALESCE(site,'-'), purged_rows)
FROM device ORDER BY serial;

\echo '== 7) 台账统计（只追加）=='
SELECT format('  台账共 %s 条：%s',
  (SELECT count(*) FROM device_event),
  (SELECT string_agg(action || '=' || cnt, ' ' ORDER BY action)
     FROM (SELECT action, count(*) AS cnt FROM device_event GROUP BY action) s));

\echo '== 8) D-1002 台账（该设备全部生命周期证据）=='
SELECT format('  #%s %s %-10s %-9s %s -> %s [%s] %s',
  lpad(id::text, 2, '0'), at::date, serial, action, COALESCE(from_state,'-'), to_state, operator, note)
FROM device_event WHERE serial = 'D-1002' ORDER BY id;

\echo '== 9) 失败路径：台账不可改不可删 =='
UPDATE device_event SET note = 'tampered' WHERE serial = 'D-1002';
DELETE FROM device_event WHERE serial = 'D-1002';
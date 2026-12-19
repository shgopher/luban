INSERT INTO conversion (conv_id, device_id, converted_at, value_cents) VALUES
  ('conv1', 'd1', '2026-12-01 10:00:00+08', 20000),
  ('conv2', 'd2', '2026-12-01 12:00:00+08', 30000),
  ('conv3', 'd3', '2026-12-01 15:00:00+08', 15000);

INSERT INTO touchpoint (click_id, device_id, channel, clicked_at) VALUES
  ('t1', 'd1', '信息流', '2026-11-28 09:00:00+08'),
  ('t2', 'd1', '搜索',   '2026-12-01 09:00:00+08'),
  ('t3', 'd1', '私域',   '2026-12-01 09:50:00+08'),
  ('t4', 'd2', '联盟',   '2026-11-25 12:00:00+08'),
  ('t5', 'd2', '信息流', '2026-11-30 12:00:00+08'),
  ('t6', 'd3', '联盟',   '2026-11-20 15:00:00+08');

INSERT INTO click_charge (click_id, device_id, channel, clicked_at, cost_cents, ctit_sec) VALUES
  ('c001', 'd1', '联盟',   '2026-12-01 09:00:00+08', 60, 120),
  ('c002', 'd1', '搜索',   '2026-12-01 09:05:00+08', 60, 45),
  ('c003', 'd2', '信息流', '2026-12-01 11:00:00+08', 60, 300),
  ('c004', 'd2', '联盟',   '2026-12-01 11:10:00+08', 60, 25),
  ('c005', 'd3', '联盟',   '2026-12-01 14:00:00+08', 60, 80);

INSERT INTO click_charge (click_id, device_id, channel, clicked_at, cost_cents, ctit_sec)
SELECT 'f' || lpad(g::text, 3, '0'),
       'd999',
       '联盟',
       timestamptz '2026-12-01 13:00:00+08' + (g || ' seconds')::interval,
       60,
       1
FROM generate_series(1, 60) AS g;
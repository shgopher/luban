-- 76.9 种子：名单版本、名单条目、客户档案（名称与编号均为虚构演示数据）
INSERT INTO watchlist_version(version, loaded_at) VALUES ('WL-2026-12-18', '2026-12-18T08:00:00Z');
INSERT INTO watchlist_entry(version, entry_id, name, list_type) VALUES
  ('WL-2026-12-18', 'SAN-001', 'ZHANG WEI',    'SANCTION'),
  ('WL-2026-12-18', 'SAN-002', 'MOHAMMED ALI', 'SANCTION'),
  ('WL-2026-12-18', 'PEP-001', 'LI NA',        'PEP');
INSERT INTO customer_profile(customer_id, full_name, risk_level) VALUES
  ('C001', '张伟', 'MID'),
  ('C002', '李娜', 'HIGH'),
  ('C003', '王芳', 'LOW');

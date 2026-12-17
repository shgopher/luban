INSERT INTO waves(wave_no, capacity) VALUES
  (1, 10),
  (2, 10),
  (3, 10);

INSERT INTO items(id, name, wave_no, effort, value) VALUES
  ('I-01', '抽取订单域',   1, 6, 5),
  ('I-02', '统一入口网关', 1, 4, 3),
  ('I-03', '订单库拆分',   2, 5, 5),
  ('I-04', '消息队列迁移', 2, 4, 4),
  ('I-05', '旧单体下线',   3, 3, 5),
  ('I-06', '灰度发布平台', 3, 4, 3),
  ('I-07', '可观测性统一', 3, 3, 2);

INSERT INTO deps(item_id, dep_id) VALUES
  ('I-03', 'I-01'),
  ('I-04', 'I-01'),
  ('I-04', 'I-02'),
  ('I-05', 'I-03'),
  ('I-05', 'I-04'),
  ('I-06', 'I-02');

INSERT INTO exit_criteria(wave_no, dim, target, actual, met) VALUES
  (1, 'traffic',  '>=20% 生产流量',        '0%',        0),
  (1, 'quality',  '错误率 <= 基线+0.1pp',  '基线+0.05pp', 1),
  (1, 'data',     '对账差异 = 0',          '0',         1),
  (1, 'deps',     '旧接口调用量 = 0',       '230 次/天',  0),
  (1, 'debt',     '新增债已登记',           '已登记 2 条', 1),
  (1, 'rollback', '回滚演练 <= 5 分钟',     '3 分钟',     1),
  (2, 'traffic',  '>=50% 生产流量',        '未测',      0),
  (3, 'traffic',  '>=100% 生产流量',       '未测',      0);
INSERT INTO action_item (incident, action, owner, due_date, verify, kind) VALUES
('支付回调超时', '回调加幂等键', 'order', CURRENT_DATE + 14, '重复回调测试', 'prevent'),
('支付回调超时', '支付成功率告警', 'order', CURRENT_DATE + 7, '注入 5% 失败', 'detect'),
('支付回调超时', '重试改指数退避', 'order', CURRENT_DATE + 21, '压测对比', 'mitigate'),
('支付回调超时', '对账缩到 5 分钟', 'finance', CURRENT_DATE + 30, '差异 5 分钟可见', 'detect'),
('支付回调超时', '发布清单加幂等检查', 'platform', CURRENT_DATE + 10, '按新清单发布', 'process');
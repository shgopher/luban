-- 重置演示数据：两个账期都还没封账，用量事件从零开始喂
TRUNCATE adjustment, bill_line, bill, usage_event, billing_period RESTART IDENTITY;

INSERT INTO billing_period (period, closed_at) VALUES
  ('2026-10', NULL),
  ('2026-11', NULL);

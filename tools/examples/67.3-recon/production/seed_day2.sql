-- 第二天：跨日单 T6 在平台入账（平台记 2026-12-18），下一窗口复核时两边对上
INSERT INTO ledger (trade_no, status, amt_cents, biz_date) VALUES
('T6', 'SUCCESS', 400, '2026-12-18');
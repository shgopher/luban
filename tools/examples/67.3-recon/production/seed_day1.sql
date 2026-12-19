-- 第一窗口 2026-12-17：平台 4 笔、渠道 5 笔（同一批单号 T1–T6）
INSERT INTO ledger (trade_no, status, amt_cents, biz_date) VALUES
('T1', 'SUCCESS',  1000, '2026-12-17'),
('T2', 'SUCCESS',  2000, '2026-12-17'),
('T3', 'REFUNDED',  500, '2026-12-17'),
('T4', 'SUCCESS',   300, '2026-12-17');

INSERT INTO channel_bill (trade_no, status, amt_cents, bill_date, paid_at) VALUES
('T1', 'SUCCESS', 1000, '2026-12-17', '2026-12-17 14:00:00'),
('T2', 'SUCCESS', 1800, '2026-12-17', '2026-12-17 15:05:00'),
('T3', 'SUCCESS',  500, '2026-12-17', '2026-12-17 15:00:00'),
('T5', 'SUCCESS',  800, '2026-12-17', '2026-12-17 16:00:00'),
('T6', 'SUCCESS',  400, '2026-12-17', '2026-12-17 23:59:55');
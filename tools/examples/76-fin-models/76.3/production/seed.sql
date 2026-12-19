INSERT INTO platform_txn (trade_no, amount_cents, status, original_voucher) VALUES
  ('P01',  10000, 'SUCCESS', 'ORIG-P01'),
  ('P02',  25000, 'SUCCESS', 'ORIG-P02'),
  ('P03', 200000, 'SUCCESS', 'ORIG-P03'),
  ('P04',   5000, 'SUCCESS', 'ORIG-P04'),
  ('P05',   8800, 'SUCCESS', 'ORIG-P05');

INSERT INTO channel_bill (trade_no, amount_cents, status, bill_date) VALUES
  ('P01',  10000, 'SUCCESS', '2026-12-17'),
  ('P02',  25000, 'REFUND',  '2026-12-17'),
  ('P03', 180000, 'SUCCESS', '2026-12-17'),
  ('P04',   5000, 'SUCCESS', '2026-12-17'),
  ('P06',  30000, 'SUCCESS', '2026-12-17');

INSERT INTO gl_check (account_code, gl_balance_cents, detail_sum_cents, biz_date) VALUES
  ('2001', 100000, 99999, '2026-12-17');
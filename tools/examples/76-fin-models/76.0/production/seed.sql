-- 76.0 演示数据：与原理版 76.0/main.go 同一组科目、账户、期初与 5 张平衡凭证。
INSERT INTO gl_account(code, name, kind) VALUES
  ('1001','库存现金','资产'),
  ('1002','存放中央银行款项','资产'),
  ('1101','客户贷款','资产'),
  ('2001','客户存款','负债'),
  ('2002','应付结算款','负债'),
  ('3001','实收资本','权益'),
  ('3002','未分配利润','权益'),
  ('4001','手续费收入','收入'),
  ('5001','利息支出','费用');

INSERT INTO account(account_no, name, gl_code, opening, balance) VALUES
  ('ACC-1001','库存现金','1001',8000,8000),
  ('ACC-1002','存放央行款项','1002',5000,5000),
  ('ACC-1101','客户贷款','1101',0,0),
  ('ACC-2001','客户存款','2001',3000,3000),
  ('ACC-2002','应付结算款','2002',0,0),
  ('ACC-3001','实收资本','3001',10000,10000),
  ('ACC-3002','未分配利润','3002',0,0),
  ('ACC-4001','手续费收入','4001',0,0),
  ('ACC-5001','利息支出','5001',0,0);

DO $$
BEGIN
  PERFORM post_voucher('V001','PAY-001','现金存入',
    '[{"acct":"ACC-1001","dr":10000,"cr":0},{"acct":"ACC-2001","dr":0,"cr":10000}]'::jsonb);
  PERFORM post_voucher('V002','PAY-002','发放贷款',
    '[{"acct":"ACC-1101","dr":50000,"cr":0},{"acct":"ACC-2001","dr":0,"cr":50000}]'::jsonb);
  PERFORM post_voucher('V003','PAY-003','收手续费',
    '[{"acct":"ACC-2001","dr":300,"cr":0},{"acct":"ACC-4001","dr":0,"cr":300}]'::jsonb);
  PERFORM post_voucher('V004','PAY-004','计提利息支出',
    '[{"acct":"ACC-5001","dr":120,"cr":0},{"acct":"ACC-2002","dr":0,"cr":120}]'::jsonb);
  PERFORM post_voucher('V005','PAY-005','现金交存央行',
    '[{"acct":"ACC-1002","dr":2000,"cr":0},{"acct":"ACC-1001","dr":0,"cr":2000}]'::jsonb);
END $$;

INSERT INTO risk_quota(customer, day_limit, used) VALUES ('C001', 200000, 0);
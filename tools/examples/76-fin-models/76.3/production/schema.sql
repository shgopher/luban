DROP TABLE IF EXISTS voucher_entry, voucher, suspense_task, recon_run, gl_check, channel_bill, platform_txn CASCADE;

CREATE TABLE platform_txn (
  trade_no         text PRIMARY KEY,
  amount_cents     bigint NOT NULL CHECK (amount_cents > 0),
  status           text NOT NULL,
  original_voucher text NOT NULL
);

CREATE TABLE channel_bill (
  trade_no     text PRIMARY KEY,
  amount_cents bigint NOT NULL CHECK (amount_cents > 0),
  status       text NOT NULL,
  bill_date    date NOT NULL
);

CREATE TABLE voucher (
  voucher_no     text PRIMARY KEY,
  biz_key        text NOT NULL UNIQUE,
  cause_code     text NOT NULL,
  origin_voucher text,
  trade_no       text NOT NULL,
  created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE voucher_entry (
  voucher_no   text NOT NULL REFERENCES voucher(voucher_no),
  line_no      int NOT NULL,
  account_code text NOT NULL,
  direction    char(1) NOT NULL CHECK (direction IN ('D', 'C')),
  amount_cents bigint NOT NULL CHECK (amount_cents > 0),
  PRIMARY KEY (voucher_no, line_no)
);

CREATE TABLE suspense_task (
  task_id      text PRIMARY KEY,
  biz_key      text NOT NULL UNIQUE,
  trade_no     text NOT NULL,
  kind         text NOT NULL,
  amount_cents bigint NOT NULL,
  owner        text NOT NULL,
  due_date     date NOT NULL,
  status       text NOT NULL DEFAULT 'OPEN',
  created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE recon_run (
  run_id              bigserial PRIMARY KEY,
  window_date         date NOT NULL,
  matched_cnt         int NOT NULL,
  diff_cnt            int NOT NULL,
  new_voucher_cnt     int NOT NULL,
  existing_voucher_cnt int NOT NULL,
  new_task_cnt        int NOT NULL,
  existing_task_cnt   int NOT NULL,
  dry_run             boolean NOT NULL DEFAULT false,
  ran_at              timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE gl_check (
  account_code      text PRIMARY KEY,
  gl_balance_cents  bigint NOT NULL,
  detail_sum_cents  bigint NOT NULL,
  biz_date          date NOT NULL
);

-- 同一张凭证在提交时校验借贷相等。约束触发器延后到 COMMIT，允许先插借、再插贷两行。
CREATE OR REPLACE FUNCTION check_voucher_balanced() RETURNS trigger AS $$
DECLARE
  v_no text := COALESCE(NEW.voucher_no, OLD.voucher_no);
  dr bigint;
  cr bigint;
BEGIN
  SELECT COALESCE(SUM(CASE WHEN direction = 'D' THEN amount_cents END), 0),
         COALESCE(SUM(CASE WHEN direction = 'C' THEN amount_cents END), 0)
    INTO dr, cr
    FROM voucher_entry
   WHERE voucher_no = v_no;
  IF dr <> cr THEN
    RAISE EXCEPTION 'voucher % unbalanced: debit=% credit=%', v_no, dr, cr;
  END IF;
  RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE CONSTRAINT TRIGGER trg_voucher_balanced
AFTER INSERT OR UPDATE OR DELETE ON voucher_entry
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW EXECUTE FUNCTION check_voucher_balanced();
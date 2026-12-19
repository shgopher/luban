CREATE TABLE institutions (
  code           text PRIMARY KEY,
  position_cents bigint NOT NULL CHECK (position_cents >= 0)
);

CREATE TABLE txns (
  id         text PRIMARY KEY,
  payer      text NOT NULL REFERENCES institutions(code),
  payee      text NOT NULL REFERENCES institutions(code),
  amt_cents  bigint NOT NULL CHECK (amt_cents > 0),
  fee_cents  bigint NOT NULL CHECK (fee_cents >= 0),
  trade_date date NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE clearing_batches (
  batch_no   text PRIMARY KEY,
  trade_date date NOT NULL,
  status     text NOT NULL CHECK (status IN ('computed', 'settled', 'cancelled')),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE clearing_entries (
  batch_no  text NOT NULL REFERENCES clearing_batches(batch_no) ON DELETE CASCADE,
  member    text NOT NULL,
  net_cents bigint NOT NULL,
  PRIMARY KEY (batch_no, member)
);

CREATE TABLE settlement_instructions (
  instruction_no text PRIMARY KEY,
  batch_no       text NOT NULL REFERENCES clearing_batches(batch_no) ON DELETE CASCADE,
  payer          text NOT NULL,
  payee          text NOT NULL,
  amt_cents      bigint NOT NULL CHECK (amt_cents > 0),
  status         text NOT NULL CHECK (status IN ('queued', 'sent')),
  created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE settlement_events (
  id             bigserial PRIMARY KEY,
  batch_no       text NOT NULL,
  instruction_no text NOT NULL,
  event          text NOT NULL,
  created_at     timestamptz NOT NULL DEFAULT now()
);

INSERT INTO institutions(code, position_cents) VALUES
  ('A', 800000), ('B', 300000), ('C', 2000000), ('D', 100000), ('CC', 0);
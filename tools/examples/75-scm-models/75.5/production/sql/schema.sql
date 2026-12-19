-- 75.5 生产版表结构：退货单、处置规则、质检记录、资金台账、赔付规则、赔付工单
CREATE TABLE return_order (
  id          integer PRIMARY KEY,
  order_no    text NOT NULL UNIQUE,
  reason      text NOT NULL CHECK (reason IN ('无理由','尺码不符','质量问题','运输破损','其他')),
  goods_cents integer NOT NULL CHECK (goods_cents > 0),
  status      text NOT NULL DEFAULT 'requested'
              CHECK (status IN ('requested','received','inspected','refunded','closed'))
);

CREATE TABLE disposition_rule (
  reason         text PRIMARY KEY,
  node           text NOT NULL,
  cost_cents     integer NOT NULL CHECK (cost_cents >= 0),
  recovery_cents integer NOT NULL CHECK (recovery_cents >= 0),
  days           integer NOT NULL CHECK (days > 0)
);

CREATE TABLE inspection (
  id             integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  return_id      integer NOT NULL REFERENCES return_order(id),
  grade          text NOT NULL CHECK (grade IN ('A','B','C','SCRAP','SUPPLIER')),
  node           text NOT NULL,
  cost_cents     integer NOT NULL CHECK (cost_cents >= 0),
  recovery_cents integer NOT NULL CHECK (recovery_cents >= 0),
  days           integer NOT NULL CHECK (days > 0),
  inspector      text NOT NULL,
  inspected_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE ledger (
  id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  return_id    integer NOT NULL REFERENCES return_order(id),
  kind         text NOT NULL CHECK (kind IN ('refund','recovery','reversal')),
  amount_cents integer NOT NULL,
  idem_key     text NOT NULL UNIQUE,
  rule_version text NOT NULL,
  note         text NOT NULL DEFAULT '',
  created_at   timestamptz NOT NULL DEFAULT now(),
  CHECK (amount_cents <> 0),
  CHECK ((kind = 'reversal') = (amount_cents < 0))
);

CREATE TABLE claim_rule (
  rule_version   text NOT NULL,
  anomaly_type   text NOT NULL,
  amount_cents   integer NOT NULL CHECK (amount_cents >= 0),
  effective_from date NOT NULL,
  PRIMARY KEY (rule_version, anomaly_type)
);

CREATE TABLE claim_ticket (
  id           integer PRIMARY KEY,
  order_no     text NOT NULL,
  anomaly_type text NOT NULL,
  rule_version text NOT NULL,
  evidence     text NOT NULL,
  reviewer     text NOT NULL,
  amount_cents integer NOT NULL CHECK (amount_cents > 0),
  status       text NOT NULL DEFAULT 'paid' CHECK (status IN ('pending','paid','reversed')),
  FOREIGN KEY (rule_version, anomaly_type) REFERENCES claim_rule(rule_version, anomaly_type)
);

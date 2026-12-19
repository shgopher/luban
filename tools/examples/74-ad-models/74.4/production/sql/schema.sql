DROP TABLE IF EXISTS deduction;
DROP TABLE IF EXISTS click_charge;
DROP TABLE IF EXISTS attribution_line;
DROP TABLE IF EXISTS touchpoint;
DROP TABLE IF EXISTS conversion;

CREATE TABLE conversion (
  conv_id      text PRIMARY KEY,
  device_id    text NOT NULL,
  converted_at timestamptz NOT NULL,
  value_cents  integer NOT NULL CHECK (value_cents > 0)
);

CREATE TABLE touchpoint (
  click_id   text PRIMARY KEY,
  device_id  text NOT NULL,
  channel    text NOT NULL,
  clicked_at timestamptz NOT NULL
);

CREATE TABLE attribution_line (
  conv_id       text NOT NULL REFERENCES conversion(conv_id),
  model         text NOT NULL,
  channel       text NOT NULL,
  credit_cents  integer NOT NULL CHECK (credit_cents > 0),
  calculated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (conv_id, model, channel)
);

CREATE TABLE click_charge (
  click_id   text PRIMARY KEY,
  device_id  text NOT NULL,
  channel    text NOT NULL,
  clicked_at timestamptz NOT NULL,
  cost_cents integer NOT NULL CHECK (cost_cents > 0),
  ctit_sec   integer,
  status     text NOT NULL DEFAULT 'billed'
             CHECK (status IN ('billed', 'deducted'))
);

CREATE TABLE deduction (
  click_id     text PRIMARY KEY REFERENCES click_charge(click_id),
  reason       text NOT NULL,
  amount_cents integer NOT NULL CHECK (amount_cents > 0),
  status       text NOT NULL DEFAULT 'deducted'
               CHECK (status IN ('deducted', 'reversed')),
  created_at   timestamptz NOT NULL DEFAULT now()
);
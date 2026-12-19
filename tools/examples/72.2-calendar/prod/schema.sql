SET client_min_messages = warning;
DROP TABLE IF EXISTS holiday CASCADE;
DROP TABLE IF EXISTS week_rule CASCADE;
DROP TABLE IF EXISTS fiscal_calendar CASCADE;

CREATE TABLE holiday (
  region text NOT NULL,
  day    date NOT NULL,
  name   text NOT NULL,
  PRIMARY KEY (region, day)
);
INSERT INTO holiday VALUES
 ('DE','2026-12-25','圣诞'),('DE','2026-12-26','节礼日'),('DE','2027-01-01','元旦'),
 ('US','2026-12-25','Christmas'),('US','2027-01-01','New Year'),
 ('JP','2026-11-23','勤労感謝の日'),('JP','2027-01-01','元日');

CREATE TABLE week_rule (
  region       text PRIMARY KEY,
  week_start   int NOT NULL CHECK (week_start BETWEEN 0 AND 6) -- 0=周日 .. 6=周六
);
INSERT INTO week_rule VALUES ('US',0),('JP',0),('DE',1),('CN',1);

CREATE TABLE fiscal_calendar (
  region       text PRIMARY KEY,
  start_month  int NOT NULL CHECK (start_month BETWEEN 1 AND 12),
  start_day    int NOT NULL CHECK (start_day BETWEEN 1 AND 31),
  label_prefix text NOT NULL,
  label_offset int NOT NULL DEFAULT 0
);
INSERT INTO fiscal_calendar VALUES ('US',10,1,'FY',1),('JP',4,1,'FY',0),('DE',1,1,'CY',0);

CREATE OR REPLACE FUNCTION is_business_day(p_region text, p_day date) RETURNS boolean AS $$
  SELECT EXTRACT(DOW FROM p_day) NOT IN (0, 6)
     AND NOT EXISTS (SELECT 1 FROM holiday WHERE region = p_region AND day = p_day);
$$ LANGUAGE sql STABLE;

CREATE OR REPLACE FUNCTION add_business_days(p_region text, p_from date, p_n int)
RETURNS date AS $$
DECLARE d date := p_from; i int := 0;
BEGIN
  IF p_n < 0 THEN
    RAISE EXCEPTION '只支持非负工作日数: %', p_n;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM week_rule WHERE region = p_region) THEN
    RAISE EXCEPTION '未知地区: %', p_region;
  END IF;
  WHILE i < p_n LOOP
    d := d + 1;
    IF is_business_day(p_region, d) THEN
      i := i + 1;
    END IF;
  END LOOP;
  RETURN d;
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION week_start_of(p_region text, p_day date) RETURNS date AS $$
DECLARE ws int;
BEGIN
  SELECT week_start INTO ws FROM week_rule WHERE region = p_region;
  IF ws IS NULL THEN
    RAISE EXCEPTION '未知地区: %', p_region;
  END IF;
  RETURN p_day - ((EXTRACT(DOW FROM p_day)::int - ws + 7) % 7);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION fiscal_year_of(p_region text, p_day date) RETURNS text AS $$
DECLARE f fiscal_calendar; start date;
BEGIN
  SELECT * INTO f FROM fiscal_calendar WHERE region = p_region;
  IF NOT FOUND THEN
    RAISE EXCEPTION '未知地区: %', p_region;
  END IF;
  start := make_date(EXTRACT(YEAR FROM p_day)::int, f.start_month, f.start_day);
  IF p_day < start THEN
    start := make_date(EXTRACT(YEAR FROM p_day)::int - 1, f.start_month, f.start_day);
  END IF;
  RETURN f.label_prefix || (EXTRACT(YEAR FROM start)::int + f.label_offset);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION add_months_clamped(p_day date, p_months int) RETURNS date AS $$
DECLARE target_first date; last_day int; d int;
BEGIN
  target_first := (date_trunc('month', p_day) + make_interval(months => p_months))::date;
  last_day := EXTRACT(DAY FROM (target_first + interval '1 month - 1 day'))::int;
  d := LEAST(EXTRACT(DAY FROM p_day)::int, last_day);
  RETURN target_first + (d - 1);
END $$ LANGUAGE plpgsql;

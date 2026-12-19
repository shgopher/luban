SET client_min_messages = warning;
DROP TABLE IF EXISTS address_template CASCADE;
DROP TABLE IF EXISTS phone_rule CASCADE;
DROP TABLE IF EXISTS name_order CASCADE;
DROP TABLE IF EXISTS unit_convert CASCADE;

CREATE TABLE address_template (
  country   text NOT NULL,
  line_no   int  NOT NULL,
  template  text NOT NULL,
  PRIMARY KEY (country, line_no)
);
INSERT INTO address_template VALUES
 ('DE', 1, '{street} {house_no}'), ('DE', 2, '{postal} {city}'),
 ('US', 1, '{street} {house_no}'), ('US', 2, '{city}, {region} {postal}'),
 ('JP', 1, '〒{postal}'), ('JP', 2, '{region} {city} {street} {house_no}');

CREATE TABLE name_order (
  region text PRIMARY KEY,
  style  text NOT NULL CHECK (style IN ('family_first', 'given_first'))
);
INSERT INTO name_order VALUES ('CN','family_first'),('JP','family_first'),('KR','family_first'),
 ('US','given_first'),('DE','given_first');

CREATE TABLE phone_rule (
  region      text PRIMARY KEY,
  calling_code text NOT NULL,
  trunk_prefix text NOT NULL DEFAULT '',
  nsn_min     int NOT NULL,
  nsn_max     int NOT NULL,
  CHECK (nsn_max >= nsn_min)
);
INSERT INTO phone_rule VALUES
 ('DE','+49','0',9,11),('US','+1','',10,10),('JP','+81','0',9,10),('CN','+86','0',11,11);

CREATE OR REPLACE FUNCTION format_address(p_country text, p_street text, p_house text,
  p_postal text, p_city text, p_region text) RETURNS text AS $$
DECLARE r record; v text; out text := '';
BEGIN
  FOR r IN SELECT line_no, template FROM address_template WHERE country = p_country ORDER BY line_no LOOP
    v := replace(replace(replace(replace(replace(r.template,
      '{street}', p_street), '{house_no}', p_house), '{postal}', p_postal),
      '{city}', p_city), '{region}', COALESCE(p_region, ''));
    out := CASE WHEN out = '' THEN v ELSE out || E'\n' || v END;
  END LOOP;
  IF out = '' THEN
    RAISE EXCEPTION '地址模板缺失: %', p_country;
  END IF;
  RETURN out;
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION normalize_phone(p_region text, p_raw text) RETURNS text AS $$
DECLARE r phone_rule; v_digits text; v_n int;
BEGIN
  SELECT * INTO r FROM phone_rule WHERE region = p_region;
  IF NOT FOUND THEN
    RAISE EXCEPTION '未知地区: %', p_region;
  END IF;
  v_digits := regexp_replace(p_raw, '[^0-9]', '', 'g');
  IF r.trunk_prefix <> '' AND left(v_digits, length(r.trunk_prefix)) = r.trunk_prefix THEN
    v_digits := substr(v_digits, length(r.trunk_prefix) + 1);
  END IF;
  v_n := length(v_digits);
  IF v_n < r.nsn_min OR v_n > r.nsn_max THEN
    RAISE EXCEPTION '号码位数不符 %: 国内有效号码 % 位，要求 %-% 位', p_region, v_n, r.nsn_min, r.nsn_max;
  END IF;
  RETURN r.calling_code || v_digits;
END $$ LANGUAGE plpgsql;

CREATE TABLE unit_convert (
  unit     text PRIMARY KEY,
  base     text NOT NULL,
  factor   numeric NOT NULL CHECK (factor > 0)
);
INSERT INTO unit_convert VALUES
 ('kg','g',1000), ('lb','g',453.59237), ('km','m',1000), ('mile','m',1609.344),
 ('inch','cm',2.54), ('ft','cm',30.48);

CREATE OR REPLACE FUNCTION convert_unit(p_value numeric, p_from text, p_to text)
RETURNS numeric AS $$
DECLARE f_from numeric; f_to numeric;
BEGIN
  SELECT factor INTO f_from FROM unit_convert WHERE unit = p_from;
  SELECT factor INTO f_to FROM unit_convert WHERE unit = p_to;
  IF f_from IS NULL OR f_to IS NULL THEN
    RAISE EXCEPTION '未知单位: % -> %', p_from, p_to;
  END IF;
  RETURN round(p_value * f_from / f_to, 4);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION display_name(p_given text, p_family text, p_region text)
RETURNS TABLE(display text, sort_key text) AS $$
DECLARE st text;
BEGIN
  SELECT style INTO st FROM name_order WHERE region = p_region;
  IF st IS NULL THEN
    RAISE EXCEPTION '未知地区: %', p_region;
  END IF;
  IF st = 'family_first' THEN
    RETURN QUERY SELECT p_family || p_given, p_family || ' ' || p_given;
  ELSE
    RETURN QUERY SELECT p_given || ' ' || p_family, p_family || ' ' || p_given;
  END IF;
END $$ LANGUAGE plpgsql;

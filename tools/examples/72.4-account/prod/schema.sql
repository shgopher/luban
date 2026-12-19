SET client_min_messages = warning;
DROP TABLE IF EXISTS region_move CASCADE;
DROP TABLE IF EXISTS account_route CASCADE;
DROP TABLE IF EXISTS account CASCADE;

CREATE TABLE account (
  account_id       text PRIMARY KEY,
  home_region      text NOT NULL,
  region_gen       int  NOT NULL DEFAULT 1 CHECK (region_gen > 0),
  status           text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
  write_frozen     boolean NOT NULL DEFAULT false,
  writes_since_move int NOT NULL DEFAULT 0
);

CREATE TABLE account_route (
  account_id  text PRIMARY KEY REFERENCES account(account_id),
  home_region text NOT NULL,
  generation  int  NOT NULL
);

CREATE TABLE region_move (
  move_id       text PRIMARY KEY,
  account_id    text NOT NULL REFERENCES account(account_id),
  from_region   text NOT NULL,
  to_region     text NOT NULL,
  state         text NOT NULL CHECK (state IN ('copying','verified','done','rolled_back','aborted')),
  rows_expected int,
  rows_copied   int,
  checksum_ok   boolean NOT NULL DEFAULT false,
  cutover_gen   int
);
CREATE UNIQUE INDEX region_move_one_active
  ON region_move (account_id) WHERE state IN ('copying','verified');

CREATE OR REPLACE FUNCTION request_route(p_account text, p_client_gen int DEFAULT 0)
RETURNS TABLE(region text, generation int) AS $$
DECLARE a account;
BEGIN
  SELECT * INTO a FROM account WHERE account_id = p_account;
  IF NOT FOUND THEN
    RAISE EXCEPTION '账号不存在: %', p_account;
  END IF;
  IF p_client_gen > 0 AND p_client_gen < a.region_gen THEN
    RAISE EXCEPTION 'stale generation: 客户端 gen=% 已是旧值，当前 %', p_client_gen, a.region_gen;
  END IF;
  RETURN QUERY SELECT a.home_region, a.region_gen;
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION authorize_region(p_account text, p_resource_region text) RETURNS void AS $$
DECLARE a account;
BEGIN
  SELECT * INTO a FROM account WHERE account_id = p_account;
  IF NOT FOUND THEN
    RAISE EXCEPTION '账号不存在: %', p_account;
  END IF;
  IF a.home_region <> p_resource_region THEN
    RAISE EXCEPTION '区域权限拒绝: 账号 % 归属 %，不能访问 % 资源', p_account, a.home_region, p_resource_region;
  END IF;
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION write_account(p_account text) RETURNS void AS $$
DECLARE a account;
BEGIN
  SELECT * INTO a FROM account WHERE account_id = p_account FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION '账号不存在: %', p_account;
  END IF;
  IF a.write_frozen THEN
    RAISE EXCEPTION '迁移冻结期间拒绝写: 账号 %', p_account;
  END IF;
  UPDATE account SET writes_since_move = writes_since_move + 1
   WHERE account_id = p_account AND home_region <> '';
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION begin_move(p_move text, p_account text, p_to text)
RETURNS text AS $$
DECLARE a account;
BEGIN
  SELECT * INTO a FROM account WHERE account_id = p_account FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION '账号不存在: %', p_account;
  END IF;
  IF a.home_region = p_to THEN
    RAISE EXCEPTION '目标区域与当前归属相同: %', p_to;
  END IF;
  INSERT INTO region_move (move_id, account_id, from_region, to_region, state, rows_expected)
  VALUES (p_move, p_account, a.home_region, p_to, 'copying', 1200);
  UPDATE account SET write_frozen = true, writes_since_move = 0 WHERE account_id = p_account;
  RETURN 'copying';
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION verify_copy(p_move text, p_rows int, p_checksum_ok boolean)
RETURNS text AS $$
DECLARE m region_move;
BEGIN
  SELECT * INTO m FROM region_move WHERE move_id = p_move FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '迁移单不存在: %', p_move; END IF;
  IF m.state <> 'copying' THEN RAISE EXCEPTION '迁移单 % 当前 state=%s，不能校验', p_move, m.state; END IF;
  IF p_rows <> m.rows_expected OR NOT p_checksum_ok THEN
    -- 注意：RAISE 会回滚本函数内已做的 UPDATE，所以失败用返回值报告，保证中止态与解冻真正落库。
    UPDATE region_move SET state = 'aborted', rows_copied = p_rows, checksum_ok = p_checksum_ok WHERE move_id = p_move;
    UPDATE account SET write_frozen = false WHERE account_id = m.account_id;
    RETURN format('aborted: 复制校验失败 行数 %s/%s checksumOK=%s，保持原归属', p_rows, m.rows_expected, p_checksum_ok);
  END IF;
  UPDATE region_move SET state = 'verified', rows_copied = p_rows, checksum_ok = true WHERE move_id = p_move;
  RETURN 'verified';
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION cutover_move(p_move text) RETURNS int AS $$
DECLARE m region_move; a account; g int;
BEGIN
  SELECT * INTO m FROM region_move WHERE move_id = p_move FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '迁移单不存在: %', p_move; END IF;
  IF m.state <> 'verified' THEN
    RAISE EXCEPTION '不能切换: 迁移单 % 当前 state=%s（必须先校验通过）', p_move, m.state;
  END IF;
  SELECT * INTO a FROM account WHERE account_id = m.account_id FOR UPDATE;
  g := a.region_gen + 1;
  UPDATE account SET home_region = m.to_region, region_gen = g, write_frozen = false, writes_since_move = 0
   WHERE account_id = a.account_id;
  UPDATE account_route SET home_region = m.to_region, generation = g WHERE account_id = a.account_id;
  UPDATE region_move SET state = 'done', cutover_gen = g WHERE move_id = p_move;
  RETURN g;
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION rollback_move(p_move text) RETURNS int AS $$
DECLARE m region_move; a account; g int;
BEGIN
  SELECT * INTO m FROM region_move WHERE move_id = p_move FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '迁移单不存在: %', p_move; END IF;
  IF m.state <> 'done' THEN
    RAISE EXCEPTION '不能回滚: 迁移单 % 当前 state=%s', p_move, m.state;
  END IF;
  SELECT * INTO a FROM account WHERE account_id = m.account_id FOR UPDATE;
  IF a.writes_since_move > 0 THEN
    RAISE EXCEPTION '不能回滚: 新区域已有 % 次写入，只能向前修', a.writes_since_move;
  END IF;
  g := a.region_gen + 1;
  UPDATE account SET home_region = m.from_region, region_gen = g, writes_since_move = 0 WHERE account_id = a.account_id;
  UPDATE account_route SET home_region = m.from_region, generation = g WHERE account_id = a.account_id;
  UPDATE region_move SET state = 'rolled_back' WHERE move_id = p_move;
  RETURN g;
END $$ LANGUAGE plpgsql;

SET client_min_messages = warning;

-- 74.8 投放平台与广告主控制台 · 生产版（PostgreSQL 16.16）
-- 表：advertiser（广告主）、campaign（计划）、ad_group（单元）、operator（操作人）、
--     agency_binding（代理商绑定）、change_log（变更流水）、approval_request（预算变更审批）。
DROP TABLE IF EXISTS approval_request CASCADE;
DROP TABLE IF EXISTS change_log CASCADE;
DROP TABLE IF EXISTS agency_binding CASCADE;
DROP TABLE IF EXISTS operator CASCADE;
DROP TABLE IF EXISTS ad_group CASCADE;
DROP TABLE IF EXISTS campaign CASCADE;
DROP TABLE IF EXISTS advertiser CASCADE;

CREATE TABLE advertiser (
  id text PRIMARY KEY,
  name text NOT NULL,
  daily_budget_cents bigint NOT NULL CHECK (daily_budget_cents > 0),
  status text NOT NULL DEFAULT 'running'
);

CREATE TABLE campaign (
  id text PRIMARY KEY,
  advertiser_id text NOT NULL REFERENCES advertiser(id),
  name text NOT NULL,
  daily_budget_cents bigint NOT NULL CHECK (daily_budget_cents > 0),
  status text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'paused')),
  version int NOT NULL DEFAULT 1
);

CREATE TABLE ad_group (
  id text PRIMARY KEY,
  campaign_id text NOT NULL REFERENCES campaign(id),
  name text NOT NULL,
  daily_budget_cents bigint NOT NULL CHECK (daily_budget_cents > 0),
  bid_cents int NOT NULL CHECK (bid_cents > 0),
  max_bid_cents int NOT NULL CHECK (max_bid_cents >= bid_cents),
  status text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'paused')),
  version int NOT NULL DEFAULT 1
);

CREATE TABLE operator (
  id text PRIMARY KEY,
  role text NOT NULL CHECK (role IN ('owner', 'operator', 'viewer', 'finance', 'agency'))
);

CREATE TABLE agency_binding (
  agency_id text NOT NULL REFERENCES operator(id),
  advertiser_id text NOT NULL REFERENCES advertiser(id),
  can_write boolean NOT NULL DEFAULT true,
  PRIMARY KEY (agency_id, advertiser_id)
);

CREATE TABLE change_log (
  id serial PRIMARY KEY,
  entity text NOT NULL,
  entity_id text NOT NULL,
  batch_id text,
  old_val jsonb NOT NULL,
  new_val jsonb NOT NULL,
  actor text NOT NULL,
  reverted boolean NOT NULL DEFAULT false
);
CREATE UNIQUE INDEX change_log_batch_once ON change_log (batch_id, entity, entity_id) WHERE batch_id IS NOT NULL;

CREATE TABLE approval_request (
  id serial PRIMARY KEY,
  campaign_id text NOT NULL REFERENCES campaign(id),
  old_budget bigint NOT NULL,
  new_budget bigint NOT NULL,
  requester text NOT NULL,
  state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'approved', 'rejected')),
  approver text
);

-- 预算层级约束：计划之和 ≤ 广告主日预算；单元之和 ≤ 计划日预算
CREATE OR REPLACE FUNCTION check_budget_tree() RETURNS trigger AS $$
DECLARE total bigint; cap bigint;
BEGIN
  IF TG_TABLE_NAME = 'campaign' THEN
    IF NEW.status <> 'running' THEN RETURN NEW; END IF;
    SELECT daily_budget_cents INTO cap FROM advertiser WHERE id = NEW.advertiser_id;
    SELECT COALESCE(sum(daily_budget_cents), 0) INTO total FROM campaign
     WHERE advertiser_id = NEW.advertiser_id AND status = 'running' AND id <> NEW.id;
    IF total + NEW.daily_budget_cents > cap THEN
      RAISE EXCEPTION '计划日预算之和 % 分超过账户日预算 % 分', total + NEW.daily_budget_cents, cap;
    END IF;
  ELSIF TG_TABLE_NAME = 'ad_group' THEN
    IF NEW.status <> 'running' THEN RETURN NEW; END IF;
    SELECT daily_budget_cents INTO cap FROM campaign WHERE id = NEW.campaign_id;
    SELECT COALESCE(sum(daily_budget_cents), 0) INTO total FROM ad_group
     WHERE campaign_id = NEW.campaign_id AND status = 'running' AND id <> NEW.id;
    IF total + NEW.daily_budget_cents > cap THEN
      RAISE EXCEPTION '单元日预算之和 % 分超过计划日预算 % 分', total + NEW.daily_budget_cents, cap;
    END IF;
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;
CREATE TRIGGER campaign_budget_tree BEFORE INSERT OR UPDATE OF daily_budget_cents, status ON campaign
FOR EACH ROW EXECUTE FUNCTION check_budget_tree();
CREATE TRIGGER ad_group_budget_tree BEFORE INSERT OR UPDATE OF daily_budget_cents, status ON ad_group
FOR EACH ROW EXECUTE FUNCTION check_budget_tree();

-- 权限：owner / operator 可写；viewer / finance 只读；agency 只能写已绑定广告主
CREATE OR REPLACE FUNCTION assert_write(p_user text, p_advertiser text) RETURNS void AS $$
DECLARE r text;
BEGIN
  SELECT role INTO r FROM operator WHERE id = p_user;
  IF r IS NULL THEN RAISE EXCEPTION '未知操作人 %', p_user; END IF;
  IF r IN ('owner', 'operator') THEN RETURN; END IF;
  IF r = 'agency' THEN
    IF EXISTS (SELECT 1 FROM agency_binding WHERE agency_id = p_user AND advertiser_id = p_advertiser AND can_write) THEN
      RETURN;
    END IF;
    RAISE EXCEPTION '代理商 % 未绑定广告主 %，无权操作', p_user, p_advertiser;
  END IF;
  RAISE EXCEPTION '只读角色 %（%）不能修改', p_user, r;
END $$ LANGUAGE plpgsql;

-- 单条改价：权限 → 上限 → 批次幂等 → 乐观锁版本 → 更新并记流水
CREATE OR REPLACE FUNCTION update_bid(p_user text, p_group text, p_new_bid int, p_expected_version int, p_batch text DEFAULT NULL)
RETURNS text AS $$
DECLARE g ad_group%ROWTYPE; adv text;
BEGIN
  SELECT * INTO g FROM ad_group WHERE id = p_group;
  IF NOT FOUND THEN RAISE EXCEPTION '单元不存在: %', p_group; END IF;
  SELECT advertiser_id INTO adv FROM campaign WHERE id = g.campaign_id;
  PERFORM assert_write(p_user, adv);
  IF p_new_bid > g.max_bid_cents THEN
    RAISE EXCEPTION '% 出价 % 分超过上限 % 分', p_group, p_new_bid, g.max_bid_cents;
  END IF;
  IF p_batch IS NOT NULL AND EXISTS (
       SELECT 1 FROM change_log WHERE batch_id = p_batch AND entity = 'ad_group' AND entity_id = p_group) THEN
    RETURN 'duplicate_skipped';
  END IF;
  IF p_expected_version <> g.version THEN
    RAISE EXCEPTION '% 版本冲突: 期望 v%，当前 v%', p_group, p_expected_version, g.version;
  END IF;
  UPDATE ad_group SET bid_cents = p_new_bid, version = version + 1 WHERE id = p_group;
  INSERT INTO change_log (entity, entity_id, batch_id, old_val, new_val, actor)
  VALUES ('ad_group', p_group, p_batch, to_jsonb(g.bid_cents), to_jsonb(p_new_bid), p_user);
  RETURN format('ok v%s bid=%s', g.version + 1, p_new_bid);
END $$ LANGUAGE plpgsql;

-- 批量提价：逐条独立事务块，失败不拖累其他单元；同批次重放幂等跳过
CREATE OR REPLACE FUNCTION batch_raise_bid(p_user text, p_batch text, p_groups text[], p_pct int)
RETURNS TABLE(group_id text, result text) AS $$
DECLARE gid text; g ad_group%ROWTYPE; newbid int; res text;
BEGIN
  FOREACH gid IN ARRAY p_groups LOOP
    BEGIN
      SELECT * INTO g FROM ad_group WHERE id = gid;
      newbid := g.bid_cents * (100 + p_pct) / 100;
      res := update_bid(p_user, gid, newbid, g.version, p_batch);
      group_id := gid; result := res; RETURN NEXT;
    EXCEPTION WHEN OTHERS THEN
      group_id := gid; result := '失败: ' || SQLERRM; RETURN NEXT;
    END;
  END LOOP;
END $$ LANGUAGE plpgsql;

-- 预算变更：涨幅 > 20% 需 owner 审批，否则自动生效
CREATE OR REPLACE FUNCTION request_budget_change(p_user text, p_campaign text, p_new_budget bigint) RETURNS text AS $$
DECLARE c campaign%ROWTYPE; pct int; rid int;
BEGIN
  SELECT * INTO c FROM campaign WHERE id = p_campaign;
  PERFORM assert_write(p_user, c.advertiser_id);
  pct := ((p_new_budget - c.daily_budget_cents) * 100 / c.daily_budget_cents);
  IF pct <= 20 THEN
    UPDATE campaign SET daily_budget_cents = p_new_budget, version = version + 1 WHERE id = p_campaign;
    INSERT INTO change_log (entity, entity_id, old_val, new_val, actor)
    VALUES ('campaign', p_campaign, to_jsonb(c.daily_budget_cents), to_jsonb(p_new_budget), p_user);
    RETURN format('auto_applied %s%%', pct);
  END IF;
  INSERT INTO approval_request (campaign_id, old_budget, new_budget, requester)
  VALUES (p_campaign, c.daily_budget_cents, p_new_budget, p_user) RETURNING id INTO rid;
  RETURN format('REQ-%s pending %s%%', rid, pct);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION decide_budget(p_req int, p_user text, p_approve boolean) RETURNS text AS $$
DECLARE r approval_request%ROWTYPE; c campaign%ROWTYPE;
BEGIN
  IF NOT EXISTS (SELECT 1 FROM operator WHERE id = p_user AND role = 'owner') THEN
    RAISE EXCEPTION '只有 owner 可以审批预算变更: %', p_user;
  END IF;
  SELECT * INTO r FROM approval_request WHERE id = p_req FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '审批单不存在: %', p_req; END IF;
  IF r.state <> 'pending' THEN RAISE EXCEPTION '审批单 % 已是 %，不可重复审批', p_req, r.state; END IF;
  IF NOT p_approve THEN
    UPDATE approval_request SET state = 'rejected', approver = p_user WHERE id = p_req;
    RETURN format('REQ-%s rejected', p_req);
  END IF;
  SELECT * INTO c FROM campaign WHERE id = r.campaign_id;
  -- 这里触发 check_budget_tree，层级超限直接报错并回滚整次审批
  UPDATE campaign SET daily_budget_cents = r.new_budget, version = version + 1 WHERE id = r.campaign_id;
  INSERT INTO change_log (entity, entity_id, old_val, new_val, actor)
  VALUES ('campaign', r.campaign_id, to_jsonb(c.daily_budget_cents), to_jsonb(r.new_budget), p_user);
  UPDATE approval_request SET state = 'approved', approver = p_user WHERE id = p_req;
  RETURN format('REQ-%s approved → %s %s 分', p_req, r.campaign_id, r.new_budget);
END $$ LANGUAGE plpgsql;

-- 回滚某条改价流水：恢复旧值、版本 +1、原流水标记 reverted
CREATE OR REPLACE FUNCTION revert_change(p_log int, p_user text) RETURNS text AS $$
DECLARE l change_log%ROWTYPE; g ad_group%ROWTYPE; adv text; restored int;
BEGIN
  SELECT * INTO l FROM change_log WHERE id = p_log FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '变更记录不存在: %', p_log; END IF;
  IF l.reverted THEN RAISE EXCEPTION '变更记录 #% 已经回滚过', p_log; END IF;
  IF l.entity <> 'ad_group' THEN RAISE EXCEPTION '只演示回滚单元改价，% 不支持', l.entity; END IF;
  SELECT * INTO g FROM ad_group WHERE id = l.entity_id;
  SELECT advertiser_id INTO adv FROM campaign WHERE id = g.campaign_id;
  PERFORM assert_write(p_user, adv);
  restored := (l.old_val #>> '{}')::int;
  UPDATE ad_group SET bid_cents = restored, version = version + 1 WHERE id = g.id;
  UPDATE change_log SET reverted = true WHERE id = p_log;
  INSERT INTO change_log (entity, entity_id, old_val, new_val, actor)
  VALUES ('ad_group', g.id, to_jsonb(g.bid_cents), to_jsonb(restored), p_user);
  RETURN format('reverted #%s → %s bid=%s v%s', p_log, g.id, restored, g.version + 1);
END $$ LANGUAGE plpgsql;
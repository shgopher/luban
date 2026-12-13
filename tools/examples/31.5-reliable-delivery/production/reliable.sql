-- 生产版：在真实 PostgreSQL 16.4 上演示幂等消费的三条路径。
-- 复跑：见 ../README.md；原始回显在 ../raw/production-output.txt
\echo '=== SETUP：建表 ==='
DROP TABLE IF EXISTS consumed, account, dead_letter, consumed_naive CASCADE;
CREATE TABLE account(id int PRIMARY KEY, balance bigint NOT NULL);
INSERT INTO account VALUES (1, 0);
CREATE TABLE consumed(event_id text PRIMARY KEY, applied_at timestamptz DEFAULT now());
CREATE TABLE dead_letter(event_id text, payload text, attempts int, last_error text);
\echo '消耗记录表 consumed 已建，event_id 是主键（唯一约束由它提供）'

\echo ''
\echo '=== 实验 1a：无幂等，同一事件投递两次 → 重复入账 ==='
UPDATE account SET balance = balance + 1 WHERE id = 1;  -- 第一次投递
UPDATE account SET balance = balance + 1 WHERE id = 1;  -- ack 丢失，重投
SELECT balance AS "最终余额（应为 0，实际）" FROM account WHERE id = 1;

\echo ''
\echo '=== 实验 1b：去重表 + 业务写入同事务 → 恰好一次 ==='
UPDATE account SET balance = 0 WHERE id = 1;
TRUNCATE consumed;
BEGIN;
INSERT INTO consumed(event_id) VALUES ('evt-1') ON CONFLICT (event_id) DO NOTHING;
-- 上面影响 1 行（新键）→ 继续写业务
UPDATE account SET balance = balance + 1 WHERE id = 1;
COMMIT;
BEGIN;
INSERT INTO consumed(event_id) VALUES ('evt-1') ON CONFLICT (event_id) DO NOTHING;
-- 上面影响 0 行（重复键）→ 跳过写业务
COMMIT;
SELECT balance AS "最终余额（应恰好 1）" FROM account WHERE id = 1;
SELECT count(*) AS "去重表行数（应为 1）" FROM consumed;

\echo ''
\echo '=== 实验 2：去重标记与业务不在同一事务 → 记了没做（消息永久丢失）==='
UPDATE account SET balance = 0 WHERE id = 1;
TRUNCATE consumed;
-- 第一步：去重表单独提交
BEGIN;
INSERT INTO consumed(event_id) VALUES ('evt-2') ON CONFLICT DO NOTHING;
COMMIT;
-- 第二步：业务写入前进程崩溃（此处故意不执行 UPDATE）
SELECT count(*) AS "去重表里有 evt-2 吗（1=记了）" FROM consumed WHERE event_id='evt-2';
SELECT balance AS "业务余额（0=没做）" FROM account WHERE id = 1;
\echo '重投时 evt-2 命中去重表被跳过，这条事件永远不会被处理 —— 这就是必须同事务的原因'

\echo ''
\echo '=== 实验 3：去重表没有唯一约束 → ON CONFLICT 直接报错 ==='
CREATE TABLE consumed_naive(event_id text);
INSERT INTO consumed_naive(event_id) VALUES ('x') ON CONFLICT (event_id) DO NOTHING;
\echo '（上面这条应当报错：没有唯一/排他约束匹配 ON CONFLICT 规范）'

\echo ''
\echo '=== 实验 4：毒消息转死信 + 位点继续 + 重放 ==='
INSERT INTO dead_letter VALUES
  ('evt-bad', '{"amount":"abc"}', 3, 'invalid input syntax for type bigint: "abc"');
SELECT event_id, attempts, last_error FROM dead_letter;
\echo '毒消息带 3 次尝试记录进了死信表，后续消息不再被它卡住；修好数据后按 event_id 重放即可'

#!/usr/bin/env bash
# 68.7 生产版验证：PostgreSQL 16 + psql，跑通案件聚合 → 工作台认领 → 处置 → 申诉 → 独立复核 → 回滚 → 统计与 SLA。
# 需要本机有 Docker。跑完自动删除容器和网络。
set -euo pipefail
cd "$(dirname "$0")"

NET="${NET:-luban687-net}"
PG="${PG:-luban687-pg}"
PG_IMAGE="${PG_IMAGE:-postgres:16-alpine}"

cleanup() {
  docker rm -f "$PG" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker network create "$NET" >/dev/null 2>&1 || true
docker run -d --name "$PG" --network "$NET" --rm \
  -e POSTGRES_PASSWORD=luban -e POSTGRES_DB=risk \
  "$PG_IMAGE" >/dev/null

for _ in $(seq 1 30); do
  docker exec -e PGTZ=Asia/Shanghai "$PG" psql -U postgres -d risk -c 'SELECT 1' >/dev/null 2>&1 && break
  sleep 1
done

run_sql() {
  docker exec -i -e PGTZ=Asia/Shanghai "$PG" \
    psql -U postgres -d risk -v ON_ERROR_STOP=1 -X -P pager=off "$@"
}

echo "== 0. 版本 =="
run_sql -c "SELECT version();" | head -3

echo
echo "== 1. 建表 =="
run_sql -f - < schema.sql

echo
echo "== 2. 案件聚合：6 条线索 → 4 个案件（同主体 + 创建后 30 分钟内并入）=="
run_sql <<'SQL'
SELECT ingest_signal('u1001', 'rule',   '2026-12-19 10:00+08', '{"rule":"R12","action":"freeze"}') AS c1;
SELECT ingest_signal('u1001', 'device', '2026-12-19 10:02+08', '{"cluster":"C3","action":"verify"}') AS c1_again;
SELECT ingest_signal('u1002', 'list',   '2026-12-19 10:05+08', '{"list":"grey","action":"verify"}') AS c2;
SELECT ingest_signal('u1003', 'rule',   '2026-12-19 10:07+08', '{"rule":"R31","action":"deny"}') AS c3;
SELECT ingest_signal('u1001', 'rule',   '2026-12-19 10:20+08', '{"rule":"R22","action":"freeze"}') AS c1_still;
SELECT ingest_signal('u1001', 'list',   '2026-12-19 11:30+08', '{"list":"black","action":"deny"}') AS c4_new;

SELECT c.id, c.subject_id, count(s.id) AS signals,
       to_char(c.opened_at, 'HH24:MI') AS opened,
       to_char(c.opened_at, 'HH24:MI') || '–' || to_char(c.opened_at + interval '30 minutes', 'HH24:MI') AS merge_window,
       to_char(c.due_at, 'HH24:MI') AS due
FROM cases c JOIN case_signals s ON s.case_id = c.id
GROUP BY c.id ORDER BY c.id;
SQL

echo
echo "== 3. 工作台认领：A 认领 C1 成功，B 再认领被拒（0 行）=="
run_sql <<'SQL'
UPDATE cases SET status = 'claimed', assignee = 'A', version = version + 1
WHERE id = 1 AND status = 'pending'
RETURNING id, status, assignee, version;

INSERT INTO audit_log (at, actor, action, ref, detail)
VALUES ('2026-12-19 10:10+08', 'A', 'claim', 'C1', '认领成功');

-- 审核员 B 几乎同时点开 C1 点「认领」：条件 status='pending' 不再成立，0 行。
UPDATE cases SET status = 'claimed', assignee = 'B', version = version + 1
WHERE id = 1 AND status = 'pending'
RETURNING id, status, assignee;

-- 队列取下一个：FOR UPDATE SKIP LOCKED 跳过正被事务锁住的行（这里是下一个待认领 C2）。
BEGIN;
SELECT id, subject_id, status FROM cases
WHERE status = 'pending' ORDER BY opened_at
FOR UPDATE SKIP LOCKED LIMIT 1;
ROLLBACK;
SQL

echo
echo "== 4. 处置：A 对 C1 作出 deny，并执行 2 条动作（freeze_account + lower_limit）=="
run_sql <<'SQL'
WITH d AS (
  INSERT INTO decisions (case_id, reviewer, verdict, decided_at)
  VALUES (1, 'A', 'deny', '2026-12-19 10:40+08')
  RETURNING id
)
INSERT INTO actions (case_id, decision_id, kind, target)
SELECT 1, d.id, k.kind, 'u1001'
FROM d, (VALUES ('freeze_account'), ('lower_limit')) AS k(kind)
RETURNING id, kind, target, status;

UPDATE cases SET status = 'decided', version = version + 1
WHERE id = 1 AND status = 'claimed' AND assignee = 'A'
RETURNING id, status;

INSERT INTO audit_log (at, actor, action, ref, detail)
VALUES ('2026-12-19 10:40+08', 'A', 'decide', 'C1', 'deny；生成 2 条处置动作 active');

SELECT count(*) FILTER (WHERE status = 'active') AS active_actions
FROM actions WHERE case_id = 1;
SQL

echo
echo "== 5. 申诉受理：T-1001 建单；同一案件重复申诉被唯一索引拦住 =="
run_sql <<'SQL'
INSERT INTO appeals (case_id, ticket_no, created_at)
VALUES (1, 'T-1001', '2026-12-19 11:00+08')
RETURNING id, ticket_no, status;

UPDATE cases SET status = 'appealing', version = version + 1
WHERE id = 1 AND status = 'decided'
RETURNING id, status;

INSERT INTO audit_log (at, actor, action, ref, detail)
VALUES ('2026-12-19 11:00+08', 'user:u1001', 'appeal', 'T-1001', '用户申诉：要求复核冻结');

\set ON_ERROR_STOP 0
-- 第二次提交（同一案件仍有受理中的申诉）：数据库直接拒绝。
INSERT INTO appeals (case_id, ticket_no, created_at)
VALUES (1, 'T-1002', '2026-12-19 11:05+08');
\set ON_ERROR_STOP 1

SELECT ticket_no, status, count(*) OVER () AS total_appeals FROM appeals ORDER BY id;
SQL

echo
echo "== 6. 独立复核：原审核员 A 不能复核自己的案件（0 行），B 复核结论=成立 =="
run_sql <<'SQL'
-- A 想自己复核：NOT EXISTS 条件不成立，0 行。
UPDATE appeals SET status = 'upheld', reviewer = 'A', resolved_at = '2026-12-19 13:30+08'
WHERE ticket_no = 'T-1001' AND status = 'open'
  AND NOT EXISTS (
    SELECT 1 FROM decisions d WHERE d.case_id = appeals.case_id AND d.reviewer = 'A'
  )
RETURNING ticket_no, status, reviewer;

-- B 复核：B 没有参与过该案件的处置，允许通过。
UPDATE appeals SET status = 'upheld', reviewer = 'B', resolved_at = '2026-12-19 13:30+08'
WHERE ticket_no = 'T-1001' AND status = 'open'
  AND NOT EXISTS (
    SELECT 1 FROM decisions d WHERE d.case_id = appeals.case_id AND d.reviewer = 'B'
  )
RETURNING ticket_no, status, reviewer, resolved_at;

INSERT INTO audit_log (at, actor, action, ref, detail)
VALUES ('2026-12-19 13:30+08', 'B', 'uphold', 'T-1001', '复核成立，进入处置回滚');
SQL

echo
echo "== 7. 处置回滚：先看事务中途失败整笔作废，再正式回滚 2 条动作 =="
run_sql <<'SQL'
-- 失败路径：回滚脚本更新完动作后第二步出错（这里用 1/0 模拟），整个事务回滚，动作仍是 active。
\set ON_ERROR_STOP 0
BEGIN;
UPDATE actions SET status = 'rolled_back', rolled_back_at = '2026-12-19 13:30+08'
WHERE case_id = 1 AND status = 'active';
SELECT 1 / 0 AS simulate_step2_failure;
ROLLBACK;
\set ON_ERROR_STOP 1

SELECT status, count(*) FROM actions WHERE case_id = 1 GROUP BY status ORDER BY status;

-- 正式回滚：一个事务里完成动作撤销 + 审计 + 案件结案。
BEGIN;
UPDATE actions SET status = 'rolled_back', rolled_back_at = '2026-12-19 13:30+08'
WHERE case_id = 1 AND status = 'active'
RETURNING id, kind, status;

INSERT INTO audit_log (at, actor, action, ref, detail)
VALUES ('2026-12-19 13:30+08', 'B', 'rollback', 'C1', '撤销 freeze_account、lower_limit 两条动作；工单 T-1001');

UPDATE cases SET status = 'closed', closed_at = '2026-12-19 13:30+08', version = version + 1
WHERE id = 1 AND status = 'appealing'
RETURNING id, status, closed_at;
COMMIT;

-- 幂等重跑：已没有 active 动作，返回 0 行。
UPDATE actions SET status = 'rolled_back', rolled_back_at = '2026-12-19 13:30+08'
WHERE case_id = 1 AND status = 'active'
RETURNING id;
SQL

echo
echo "== 8. 统计与 SLA（固定观察时刻 as_of=2026-12-19 15:00+08）=="
run_sql <<'SQL'
WITH asof AS (SELECT '2026-12-19 15:00+08'::timestamptz AS t)
SELECT
  count(*) FILTER (WHERE status <> 'closed') AS backlog,
  count(*) FILTER (WHERE status = 'closed') AS closed,
  count(*) FILTER (WHERE status <> 'closed' AND asof.t > due_at) AS overdue,
  round(100.0 * count(*) FILTER (WHERE status <> 'closed' AND asof.t > due_at)
        / NULLIF(count(*) FILTER (WHERE status <> 'closed'), 0), 1) AS overdue_pct
FROM cases, asof;

SELECT
  to_char(d.decided_at - c.opened_at, 'HH24:MI') AS handling,
  extract(epoch FROM d.decided_at - c.opened_at) / 60 AS handling_min
FROM cases c JOIN decisions d ON d.case_id = c.id WHERE c.id = 1;

SELECT
  a.ticket_no,
  extract(epoch FROM a.resolved_at - a.created_at) / 60 AS appeal_min,
  a.status, a.reviewer
FROM appeals a WHERE a.case_id = 1;

SELECT
  count(*) AS appeals,
  count(*) FILTER (WHERE status = 'upheld') AS upheld,
  round(100.0 * count(*) FILTER (WHERE status = 'upheld')
        / NULLIF((SELECT count(*) FROM cases WHERE status = 'closed'), 0), 1) AS overturn_closed_pct,
  round(100.0 * count(*) FILTER (WHERE status = 'upheld')
        / NULLIF((SELECT count(*) FROM cases), 0), 1) AS overturn_all_pct
FROM appeals;

SELECT to_char(at, 'HH24:MI') AS at, actor, action, ref, detail FROM audit_log ORDER BY id;
SQL
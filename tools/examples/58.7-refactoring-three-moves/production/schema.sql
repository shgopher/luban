CREATE TABLE refactors (
  id         TEXT PRIMARY KEY,                                      -- 如 RF-001
  title      TEXT    NOT NULL,
  kind       TEXT    NOT NULL CHECK (kind IN ('救火','优化','重构')),
  impact     INTEGER NOT NULL CHECK (impact BETWEEN 1 AND 5),       -- 影响面 1–5 分
  urgency    INTEGER NOT NULL CHECK (urgency BETWEEN 1 AND 5),      -- 紧急度 1–5 分
  weeks      INTEGER NOT NULL CHECK (weeks > 0),                    -- 预估工期（周）
  owner      TEXT    NOT NULL CHECK (length(owner) > 0),            -- 负责人，写个人或小队
  deadline   TEXT    NOT NULL CHECK (deadline LIKE '____-__-__'),   -- 截止日，不许写“以后”
  benefit    TEXT    NOT NULL CHECK (length(benefit) > 0),          -- 阶段结束的可量化收益
  depends_on TEXT,                                                  -- 依赖的编号，没有就 NULL
  status     TEXT    NOT NULL DEFAULT 'planned'
                     CHECK (status IN ('planned','dropped','done'))
);

-- 计划视图：筛选（影响面 ≥ 2）→ 分类（救火→优化→重构）→ 组内排序 → 每段 ≤ 12 周
CREATE VIEW v_plan AS
WITH RECURSIVE kept AS (
  SELECT id, title, kind, impact, urgency, weeks, owner, deadline, benefit, depends_on,
         CASE kind WHEN '救火' THEN 1 WHEN '优化' THEN 2 ELSE 3 END AS kind_rank
  FROM refactors
  WHERE status = 'planned' AND impact >= 2
),
ordered AS (
  SELECT *,
         ROW_NUMBER() OVER (ORDER BY kind_rank, urgency DESC, impact DESC, weeks ASC, id) AS rn
  FROM kept
),
walk(rn, id, title, kind, kind_rank, impact, urgency, weeks, owner, deadline, benefit, phase, used) AS (
  SELECT rn, id, title, kind, kind_rank, impact, urgency, weeks, owner, deadline, benefit,
         1, weeks
  FROM ordered WHERE rn = 1
  UNION ALL
  SELECT o.rn, o.id, o.title, o.kind, o.kind_rank, o.impact, o.urgency, o.weeks, o.owner,
         o.deadline, o.benefit,
         CASE WHEN o.kind_rank <> w.kind_rank OR w.used + o.weeks > 12
              THEN w.phase + 1 ELSE w.phase END,
         CASE WHEN o.kind_rank <> w.kind_rank OR w.used + o.weeks > 12
              THEN o.weeks ELSE w.used + o.weeks END
  FROM walk w JOIN ordered o ON o.rn = w.rn + 1
)
SELECT rn, phase, id, title, kind, impact, urgency, weeks, owner, deadline, benefit,
       used AS phase_weeks
FROM walk;
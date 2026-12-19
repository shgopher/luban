-- 68.7 生产版表结构（PostgreSQL 16）
-- 案件、线索、处置、执行动作、申诉、审计 六张表；约束在数据库层兜底，不靠应用自觉。

CREATE TABLE cases (
  id           bigserial PRIMARY KEY,
  subject_type varchar(16) NOT NULL,
  subject_id   varchar(64) NOT NULL,
  status       varchar(16) NOT NULL DEFAULT 'pending'
               CHECK (status IN ('pending', 'claimed', 'decided', 'appealing', 'closed')),
  assignee     varchar(32),
  opened_at    timestamptz NOT NULL,
  due_at       timestamptz NOT NULL,
  closed_at    timestamptz,
  version      int NOT NULL DEFAULT 0
);
CREATE INDEX cases_status_idx ON cases (status, opened_at);

CREATE TABLE case_signals (
  id        bigserial PRIMARY KEY,
  case_id   bigint NOT NULL REFERENCES cases(id),
  source    varchar(16) NOT NULL,
  signal_at timestamptz NOT NULL,
  detail    jsonb NOT NULL,
  UNIQUE (case_id, source, signal_at, detail)
);

CREATE TABLE decisions (
  id         bigserial PRIMARY KEY,
  case_id    bigint NOT NULL REFERENCES cases(id),
  reviewer   varchar(32) NOT NULL,
  verdict    varchar(16) NOT NULL CHECK (verdict IN ('release', 'deny', 'freeze', 'limit')),
  decided_at timestamptz NOT NULL
);

CREATE TABLE actions (
  id              bigserial PRIMARY KEY,
  case_id         bigint NOT NULL REFERENCES cases(id),
  decision_id     bigint NOT NULL REFERENCES decisions(id),
  kind            varchar(32) NOT NULL,
  target          varchar(64) NOT NULL,
  status          varchar(16) NOT NULL DEFAULT 'active'
                  CHECK (status IN ('active', 'rolled_back')),
  rolled_back_at  timestamptz,
  UNIQUE (decision_id, kind, target)
);

CREATE TABLE appeals (
  id          bigserial PRIMARY KEY,
  case_id     bigint NOT NULL REFERENCES cases(id),
  ticket_no   varchar(32) NOT NULL UNIQUE,
  status      varchar(16) NOT NULL DEFAULT 'open'
              CHECK (status IN ('open', 'upheld', 'rejected')),
  created_at  timestamptz NOT NULL,
  reviewer    varchar(32),
  resolved_at timestamptz
);
-- 同一个案件最多只能有一条「受理中」的申诉：重复提交被数据库直接挡住。
CREATE UNIQUE INDEX appeals_one_open_per_case ON appeals (case_id) WHERE status = 'open';

CREATE TABLE audit_log (
  id     bigserial PRIMARY KEY,
  at     timestamptz NOT NULL,
  actor  varchar(32) NOT NULL,
  action varchar(32) NOT NULL,
  ref    varchar(64) NOT NULL,
  detail text NOT NULL
);

-- 接入一条线索：同主体、且落在已有案件创建后 30 分钟内的，并入该案件；否则新开案件。
CREATE OR REPLACE FUNCTION ingest_signal(
  p_subject text,
  p_source  text,
  p_at      timestamptz,
  p_detail  text
) RETURNS bigint LANGUAGE plpgsql AS $$
DECLARE
  v_case_id bigint;
BEGIN
  SELECT id INTO v_case_id
  FROM cases
  WHERE subject_id = p_subject
    AND p_at >= opened_at
    AND p_at <= opened_at + interval '30 minutes'
  ORDER BY opened_at DESC
  LIMIT 1;

  IF v_case_id IS NULL THEN
    INSERT INTO cases (subject_type, subject_id, status, opened_at, due_at)
    VALUES ('user', p_subject, 'pending', p_at, p_at + interval '4 hours')
    RETURNING id INTO v_case_id;
  END IF;

  INSERT INTO case_signals (case_id, source, signal_at, detail)
  VALUES (v_case_id, p_source, p_at, p_detail::jsonb)
  ON CONFLICT DO NOTHING;

  RETURN v_case_id;
END $$;
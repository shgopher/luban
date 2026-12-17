PRAGMA foreign_keys = ON;

CREATE TABLE waves (
  wave_no  INTEGER PRIMARY KEY CHECK (wave_no >= 1),
  capacity INTEGER NOT NULL CHECK (capacity > 0),
  status   TEXT NOT NULL DEFAULT 'planned'
           CHECK (status IN ('planned', 'active', 'done', 'rolled_back'))
);

CREATE TABLE items (
  id      TEXT PRIMARY KEY,
  name    TEXT NOT NULL,
  wave_no INTEGER NOT NULL REFERENCES waves(wave_no),
  effort  INTEGER NOT NULL CHECK (effort > 0),
  value   INTEGER NOT NULL CHECK (value BETWEEN 1 AND 5),
  status  TEXT NOT NULL DEFAULT 'todo'
          CHECK (status IN ('todo', 'active', 'done', 'rolled_back'))
);

CREATE TABLE deps (
  item_id TEXT NOT NULL REFERENCES items(id),
  dep_id  TEXT NOT NULL REFERENCES items(id),
  PRIMARY KEY (item_id, dep_id),
  CHECK (item_id <> dep_id)
);

CREATE TABLE exit_criteria (
  wave_no INTEGER NOT NULL REFERENCES waves(wave_no),
  dim     TEXT NOT NULL
          CHECK (dim IN ('traffic', 'quality', 'data', 'deps', 'debt', 'rollback')),
  target  TEXT NOT NULL,
  actual  TEXT NOT NULL DEFAULT '未测',
  met     INTEGER NOT NULL DEFAULT 0 CHECK (met IN (0, 1)),
  PRIMARY KEY (wave_no, dim)
);

-- 退出标准没全部达标，不能把这一波标成 done
CREATE TRIGGER trg_done_needs_criteria
BEFORE UPDATE OF status ON waves
WHEN NEW.status = 'done'
  AND EXISTS (SELECT 1 FROM exit_criteria
              WHERE wave_no = NEW.wave_no AND met = 0)
BEGIN
  SELECT RAISE(ABORT, '退出标准未全部达标，禁止把这一波标成 done');
END;

-- 上一波没完成，不能把下一波标成 active
CREATE TRIGGER trg_next_wave_gate
BEFORE UPDATE OF status ON waves
WHEN NEW.status = 'active' AND NEW.wave_no > 1
  AND (SELECT status FROM waves WHERE wave_no = NEW.wave_no - 1) <> 'done'
BEGIN
  SELECT RAISE(ABORT, '上一波还没完成，禁止开新波');
END;
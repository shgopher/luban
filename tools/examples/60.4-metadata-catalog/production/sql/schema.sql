DROP SCHEMA IF EXISTS meta CASCADE;
CREATE SCHEMA meta;

CREATE TABLE meta.dataset (
  name text PRIMARY KEY,
  owner text,
  level text,
  description text
);

CREATE TABLE meta.dataset_column (
  dataset_name text NOT NULL REFERENCES meta.dataset(name) ON DELETE CASCADE,
  column_name text NOT NULL,
  classification text,
  PRIMARY KEY (dataset_name, column_name)
);

CREATE TABLE meta.task (
  name text PRIMARY KEY,
  sql text NOT NULL,
  status text NOT NULL CHECK (status IN ('COMPLETE', 'UNRESOLVED')),
  error text
);

CREATE TABLE meta.lineage_edge (
  src_table text NOT NULL REFERENCES meta.dataset(name),
  dst_table text NOT NULL REFERENCES meta.dataset(name),
  task_name text NOT NULL REFERENCES meta.task(name),
  PRIMARY KEY (src_table, dst_table, task_name)
);

CREATE TABLE meta.column_edge (
  src_ref text NOT NULL,
  dst_ref text NOT NULL,
  task_name text NOT NULL REFERENCES meta.task(name),
  PRIMARY KEY (src_ref, dst_ref, task_name)
);

CREATE TABLE meta.ingest_run (
  run_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  finished_at timestamptz NOT NULL,
  tables_seen int NOT NULL,
  unresolved int NOT NULL
);

-- 发布门禁：缺 owner、解析失败、采集过期，任何一项都拦住发布。
CREATE VIEW meta.v_publish_gate AS
SELECT
  (SELECT count(*) FROM meta.dataset WHERE owner IS NULL OR owner = '') AS missing_owner,
  (SELECT count(*) FROM meta.task WHERE status = 'UNRESOLVED') AS unresolved_tasks,
  (SELECT CASE WHEN coalesce(now() - max(finished_at), interval '999 hours') > interval '24 hours'
               THEN 1 ELSE 0 END FROM meta.ingest_run) AS stale;

-- 表级影响面：递归查询下游，UNION 去重防止环导致死循环。
CREATE VIEW meta.v_impact AS
WITH RECURSIVE walk(src, dst) AS (
  SELECT src_table, dst_table FROM meta.lineage_edge
  UNION
  SELECT w.src, e.dst_table
  FROM walk w JOIN meta.lineage_edge e ON e.src_table = w.dst
)
SELECT src, dst FROM walk;
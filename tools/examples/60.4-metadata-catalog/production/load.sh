#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
source ./env.sh

DS=${1:-data/datasets.csv}
COLS=${2:-data/columns.csv}
TASKS=${3:-data/tasks.csv}
EDGES=${4:-data/edges.csv}
CEDGES=${5:-data/column_edges.csv}

cat <<SQL | psqlq -q
BEGIN;
TRUNCATE meta.column_edge, meta.lineage_edge, meta.dataset_column, meta.task, meta.dataset, meta.ingest_run RESTART IDENTITY CASCADE;
\copy meta.dataset(name, owner, level, description) FROM '/work/$DS' WITH (FORMAT csv, HEADER true)
\copy meta.dataset_column(dataset_name, column_name, classification) FROM '/work/$COLS' WITH (FORMAT csv, HEADER true)
\copy meta.task(name, sql, status, error) FROM '/work/$TASKS' WITH (FORMAT csv, HEADER true)
\copy meta.lineage_edge(src_table, dst_table, task_name) FROM '/work/$EDGES' WITH (FORMAT csv, HEADER true)
\copy meta.column_edge(src_ref, dst_ref, task_name) FROM '/work/$CEDGES' WITH (FORMAT csv, HEADER true)
INSERT INTO meta.ingest_run(finished_at, tables_seen, unresolved)
  SELECT now(), (SELECT count(*) FROM meta.dataset), (SELECT count(*) FROM meta.task WHERE status = 'UNRESOLVED');
COMMIT;
SQL
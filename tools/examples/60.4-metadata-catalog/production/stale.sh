#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
source ./env.sh

psqlq -q -c "UPDATE meta.ingest_run SET finished_at = now() - interval '30 hours'"
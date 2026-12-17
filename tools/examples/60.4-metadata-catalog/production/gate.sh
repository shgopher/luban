#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
source ./env.sh

row=$(psqlq -q -At -F' ' -c "SELECT missing_owner, unresolved_tasks, stale FROM meta.v_publish_gate")
read -r missing_owner unresolved stale <<<"$row"
echo "gate: missing_owner=$missing_owner unresolved=$unresolved stale=$stale"
if [ "$missing_owner" -gt 0 ] || [ "$unresolved" -gt 0 ] || [ "$stale" -gt 0 ]; then
  echo "PUBLISH BLOCKED"
  exit 1
fi
echo "PUBLISH OK"
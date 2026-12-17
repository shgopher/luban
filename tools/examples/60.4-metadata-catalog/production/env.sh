set -euo pipefail

CONTAINER=luban604-pg
IMAGE=postgres:16-alpine
PORT=55436
DBUSER=meta
DBNAME=meta
export PGPASSWORD=meta_pw

psqlq() {
  docker exec -i -w /work -e PGPASSWORD="$PGPASSWORD" "$CONTAINER" \
    psql -X -v ON_ERROR_STOP=1 -U "$DBUSER" -d "$DBNAME" "$@"
}
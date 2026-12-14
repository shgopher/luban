#!/bin/sh
# 本机复跑：sh run.sh > raw/production-raw.txt 2>&1
set +e
D=$(cd "$(dirname "$0")" && pwd)
printf '### env\n'
go version
printf '\n### principle: go vet + go run\n'
(cd "$D/principle" && go vet ./... && go run .)
printf 'principle rc=%s\n' "$?"
printf '\n### production: go vet + build\n'
(cd "$D/production" && go vet ./... && go build -o /tmp/pkgate266 .)
printf 'build rc=%s\n' "$?"
BIN=/tmp/pkgate266
RULES="$D/rules.json"
BASE="$D/baseline.json"
V="$D/fixtures/violations"
F="$D/fixtures/fixed"
C="$D/fixtures/cycle"
printf '\n### case1 strict on violations\n'
"$BIN" -module "$V" -rules "$RULES" 2>&1
printf 'rc=%s\n' "$?"
printf '\n### case2 dry-run on violations\n'
"$BIN" -module "$V" -rules "$RULES" -dry-run 2>&1
printf 'rc=%s\n' "$?"
printf '\n### case3 baseline rollback\n'
"$BIN" -module "$V" -rules "$RULES" -baseline "$BASE" 2>&1
printf 'rc=%s\n' "$?"
printf '\n### case4 strict on fixed\n'
"$BIN" -module "$F" -rules "$RULES" 2>&1
printf 'rc=%s\n' "$?"
printf '\n### case5 missing rules\n'
"$BIN" -module "$V" -rules "$D/no-such-rules.json" 2>&1
printf 'rc=%s\n' "$?"
printf '\n### case6 real import cycle (go build)\n'
(cd "$C" && go build ./... 2>&1)
printf 'rc=%s\n' "$?"
printf '\n### case6b gate sees the cycle\n'
"$BIN" -module "$C" -rules "$RULES" 2>&1
printf 'rc=%s\n' "$?"
printf '\n### case7 internal visibility (go build)\n'
(cd "$D/fixtures/internal-only/outsider" && go build ./... 2>&1)
printf 'rc=%s\n' "$?"
printf '\n### case8 pkg is importable (go run)\n'
(cd "$D/fixtures/internal-only/outsider" && go run ./pkgmain 2>&1)
printf 'rc=%s\n' "$?"
printf '\n### case9 one directory two packages (go build)\n'
(cd "$D/fixtures/two-packages" && go build ./... 2>&1)
printf 'rc=%s\n' "$?"

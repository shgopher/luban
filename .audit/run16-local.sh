#!/bin/sh
set -u
cd /Users/shgopher/Desktop/family/luban/tools/examples/1.6-ai-requirements-pipeline || exit 1
echo "== env =="
go version
echo "== source sha1 =="
shasum -a 1 principle/main.go prod/main.go
echo "== principle =="
GO111MODULE=off go run principle/main.go
echo "principle exit=$?"
echo "== prod build =="
GO111MODULE=off go build -o gate16-local prod/main.go || exit 1
for d in ok bad-prd bad-design bad-spec bad-plan bad-evidence bad-note missing; do
  echo "--- $d"
  ./gate16-local -dir "prod/fixtures/$d"
  echo "exit=$?"
done
echo "== apply / rollback =="
./gate16-local -dir prod/fixtures/ok -apply
echo "apply exit=$?"
shasum -a 256 prod/fixtures/ok/decision.md prod/fixtures/ok/decision.bak
printf '\nTAMPER\n' >> prod/fixtures/ok/decision.md
shasum -a 256 prod/fixtures/ok/decision.md
./gate16-local -dir prod/fixtures/ok -rollback
echo "rollback exit=$?"
shasum -a 256 prod/fixtures/ok/decision.md
echo "== end =="

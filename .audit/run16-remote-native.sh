#!/bin/sh
set -u
cd /root/luban16-20261216 || exit 1
echo "== env =="
uname -a
head -3 /etc/os-release
go version
echo "== source sha1 =="
sha1sum principle/main.go prod/main.go
echo "== principle =="
GO111MODULE=off go build -o principle16 principle/main.go || exit 1
./principle16
echo "principle exit=$?"
echo "== prod build =="
GO111MODULE=off go build -o gate16 prod/main.go || exit 1
for d in ok bad-prd bad-design bad-spec bad-plan bad-evidence bad-note missing; do
  echo "--- $d"
  ./gate16 -dir "prod/fixtures/$d"
  echo "exit=$?"
done
echo "== apply / rollback =="
./gate16 -dir prod/fixtures/ok -apply
echo "apply exit=$?"
sha256sum prod/fixtures/ok/decision.md prod/fixtures/ok/decision.bak
printf '\nTAMPER\n' >> prod/fixtures/ok/decision.md
sha256sum prod/fixtures/ok/decision.md
./gate16 -dir prod/fixtures/ok -rollback
echo "rollback exit=$?"
sha256sum prod/fixtures/ok/decision.md
echo "== end =="

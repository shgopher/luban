#!/bin/sh
set -u
cd /root/luban16-20261216 || exit 1
echo "== env =="
uname -a
docker --version
echo "== build in golang:1.24-alpine =="
docker run --rm --network none -v /root/luban16-20261216:/work -w /work -e GO111MODULE=off golang:1.24-alpine sh -c 'go version && go build -o gate16 prod/main.go && go build -o principle16 principle/main.go'
echo "build exit=$?"
echo "== principle in alpine:3.20 =="
docker run --rm --network none -v /root/luban16-20261216:/work -w /work alpine:3.20 sh -c './principle16; echo "principle exit=$?"'
echo "== prod in alpine:3.20 =="
for d in ok bad-prd bad-design bad-spec bad-plan bad-evidence bad-note missing; do
  echo "--- $d"
  docker run --rm --network none -v /root/luban16-20261216:/work -w /work alpine:3.20 sh -c "./gate16 -dir prod/fixtures/$d; echo \"exit=\$?\""
done
echo "== apply / rollback in alpine:3.20 =="
docker run --rm --network none -v /root/luban16-20261216:/work -w /work alpine:3.20 sh -c './gate16 -dir prod/fixtures/ok -apply; echo "apply exit=$?"; sha256sum prod/fixtures/ok/decision.md prod/fixtures/ok/decision.bak; printf "\nTAMPER\n" >> prod/fixtures/ok/decision.md; sha256sum prod/fixtures/ok/decision.md; ./gate16 -dir prod/fixtures/ok -rollback; echo "rollback exit=$?"; sha256sum prod/fixtures/ok/decision.md'
echo "== end =="

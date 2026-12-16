#!/bin/bash
# 在远程 Ubuntu 上执行：用 golang:1.24-alpine 容器编译并跑完所有夹具，回显落 raw/。
set -u
cd /root/luban22-20261216 || exit 9
docker run --rm -v "$PWD:/work" -w /work golang:1.24-alpine sh -c '
  echo "GO_VERSION=$(go version)"
  CGO_ENABLED=0 GO111MODULE=off go build -o /tmp/luban22-gate production/main.go || exit 8
  GO111MODULE=off go run principle/main.go > raw/remote-docker-principle.txt
  for f in fixed review bad-dangling bad-xml; do
    /tmp/luban22-gate -bpmn fixtures/$f.bpmn -durations fixtures/durations.csv > raw/remote-docker-$f.txt 2>&1
    echo "REAL_RC=$?" >> raw/remote-docker-$f.txt
  done
  /tmp/luban22-gate -bpmn fixtures/fixed.bpmn -durations fixtures/durations.csv -apply -out raw/report.json > raw/remote-docker-apply.txt
  echo "REAL_RC=$?" >> raw/remote-docker-apply.txt
  sha256sum raw/report.json >> raw/remote-docker-apply.txt
  cat raw/remote-docker-fixed.txt raw/remote-docker-review.txt raw/remote-docker-bad-dangling.txt raw/remote-docker-bad-xml.txt
'

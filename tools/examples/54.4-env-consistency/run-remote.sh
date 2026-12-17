#!/bin/bash
# 在远程 Ubuntu 上执行；只用 --rm 容器，容器内 /work 随容器销毁。
set -u
cd "$(dirname "$0")" || exit 1
LOG="raw/remote-final.log"
: > "$LOG"
exec > >(tee -a "$LOG") 2>&1

echo "host: $(uname -a)"
echo "docker: $(docker version --format '{{.Server.Version}}')"
echo "date: $(date -u '+%Y-%m-%dT%H:%M:%SZ')"

echo
echo "========== 原理版：Go 漂移检查器 =========="
docker run --rm -i -v "$PWD/principle:/work:ro" -w /work golang:1.24.5-alpine sh -s <<'SH'
go version
echo '$ go build -o /tmp/check_env check_env.go'
go build -o /tmp/check_env check_env.go
echo "build rc=$?"
echo
echo '$ /tmp/check_env -staging staging.json -prod prod.json'
/tmp/check_env -staging staging.json -prod prod.json
echo "rc=$?"
echo
echo '$ /tmp/check_env -staging staging.json -prod prod.json -report-only'
/tmp/check_env -staging staging.json -prod prod.json -report-only
echo "rc=$?"
echo
echo '$ /tmp/check_env -staging staging-fixed.json -prod prod.json'
/tmp/check_env -staging staging-fixed.json -prod prod.json
echo "rc=$?"
echo
echo '$ /tmp/check_env -staging missing.json -prod prod.json'
/tmp/check_env -staging missing.json -prod prod.json
echo "rc=$?"
SH

echo
echo "========== 生产版：Kustomize overlay 的镜像差异 =========="
docker run --rm -i -v "$PWD/verify/kustomize:/work" -w /work alpine:3.20 sh -s <<'SH'
cd /work
sh ./run.sh
SH

echo
echo "========== 生产版：Terraform 漂移检测 =========="
docker run --rm -i --entrypoint sh -v "$PWD/verify/terraform:/work" -w /work hashicorp/terraform:1.10.5 -s <<'SH'
cd /work
sh ./run.sh
SH

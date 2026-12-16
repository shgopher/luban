#!/usr/bin/env bash
# 在远程 Ubuntu 上复跑 6.6 的实测；只创建自己的目录 / 容器 / 卷，不删既有内容。
set -u
WORK=${WORK:-/root/luban66-20261216-repro}
mkdir -p "$WORK/raw" "$WORK/app"
cd "$WORK" || exit 1

printf '=== ENV ===\n' | tee raw/env.txt
date -u +%FT%TZ | tee -a raw/env.txt
. /etc/os-release
printf 'OS=%s\n' "$PRETTY_NAME" | tee -a raw/env.txt
uname -r | tee -a raw/env.txt
docker version --format 'docker={{.Server.Version}}' | tee -a raw/env.txt
go version | tee -a raw/env.txt

# 1. 扫描门禁：有补丁的 HIGH 必须让流水线红
docker volume create luban66-trivy-cache >/dev/null
docker run --rm -v luban66-trivy-cache:/root/.cache/trivy \
  aquasec/trivy:0.58.1 image --severity HIGH,CRITICAL --ignore-unfixed \
  --exit-code 1 alpine:3.20 > raw/gate-alpine320.txt 2>&1
printf 'gate_exit=%s\n' "$?" >> raw/gate-alpine320.txt

# 2. 换基础镜像：同样命令对 distroless 返回绿
docker run --rm -v luban66-trivy-cache:/root/.cache/trivy \
  aquasec/trivy:0.58.1 image --severity HIGH,CRITICAL --ignore-unfixed \
  --exit-code 1 gcr.io/distroless/static-debian12:nonroot > raw/gate-distroless.txt 2>&1
printf 'gate_exit=%s\n' "$?" >> raw/gate-distroless.txt

# 3. SBOM
docker run --rm -v luban66-trivy-cache:/root/.cache/trivy \
  aquasec/trivy:0.58.1 image --format spdx-json --scanners vuln --quiet \
  alpine:3.20 > raw/alpine320.spdx.json 2>/dev/null
jq -r '{spdxVersion, name, packages:(.packages|length)}' raw/alpine320.spdx.json > raw/sbom-summary.txt

# 4. 本地仓库 + cosign：签 digest，覆盖 tag 后验签失败，验不可变引用成功
docker run -d --rm --name luban66-reg-repro -p 127.0.0.1:5000:5000 registry:2 >/dev/null
sleep 2
curl -fsSL --max-time 180 -o cosign \
  https://github.com/sigstore/cosign/releases/download/v2.4.1/cosign-linux-amd64
chmod +x cosign
COSIGN_PASSWORD= ./cosign generate-key-pair >/dev/null 2>&1

printf 'FROM alpine:3.20\nLABEL demo.luban66=app3\n' > app/Dockerfile
docker build -q -t localhost:5000/luban66/app3:v1-signed app >/dev/null
docker push localhost:5000/luban66/app3:v1-signed >/dev/null 2>&1
DG=$(docker inspect -f '{{range .RepoDigests}}{{println .}}{{end}}' localhost:5000/luban66/app3:v1-signed | grep localhost | cut -d@ -f2)
COSIGN_PASSWORD= ./cosign sign --key cosign.key --allow-insecure-registry \
  --tlog-upload=false -y "localhost:5000/luban66/app3@${DG}" >/dev/null 2>&1

printf 'FROM alpine:3.22\nLABEL demo.luban66=app3\n' > app/Dockerfile
docker build -q -t localhost:5000/luban66/app3:v1 app >/dev/null
docker push localhost:5000/luban66/app3:v1 >/dev/null 2>&1
./cosign verify --key cosign.pub --allow-insecure-registry --insecure-ignore-tlog \
  localhost:5000/luban66/app3:v1 > raw/verify-mutable.txt 2>&1
printf 'verify_mutable_exit=%s\n' "$?" >> raw/verify-mutable.txt
./cosign verify --key cosign.pub --allow-insecure-registry --insecure-ignore-tlog \
  localhost:5000/luban66/app3:v1-signed > raw/verify-rollback.txt 2>&1
printf 'verify_rollback_exit=%s\n' "$?" >> raw/verify-rollback.txt

# 5. 原理版
go run principle/triage/main.go principle/triage/fixture.json > raw/principle-triage.txt 2>&1
for i in 0 1 2 3 4; do
  jq -c ".[$i]" principle/admission/cases.json > principle/admission/case.json
  go run principle/admission/main.go principle/admission/case.json >> raw/principle-admission.txt 2>&1
done

printf '=== DONE: %s ===\n' "$WORK"

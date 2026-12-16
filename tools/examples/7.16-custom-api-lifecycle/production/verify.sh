#!/bin/bash
# 远程 Ubuntu + kind v1.31.0 上的可复跑验证脚本；只创建/改动本脚本自建的 luban716 对象。
set -u
D=/root/luban716-verify-20261215/production
C=d78-control-plane
K="docker exec $C kubectl"

echo '### ENV'
date -u '+UTC %Y-%m-%d %H:%M:%S'
docker version --format 'docker server {{.Server.Version}}'
$K version 2>/dev/null | head -4

echo '### 0 namespace'
$K get ns luban716 >/dev/null 2>&1 || $K create namespace luban716

echo '### 1 CRD without /status'
docker exec -i $C kubectl apply -f - < $D/crd-no-status.yaml
$K get --raw /apis/apps.luban716.dev/v1

echo '### 2 create MinerSet'
docker exec -i $C kubectl apply -f - < $D/minerset.yaml
printf 'generation/spec.replicas/status.observed/status.ready = '
$K get minerset ms-1 -n luban716 -o jsonpath='{.metadata.generation} {.spec.replicas} {.status.observedGeneration} {.status.ready}'
echo

echo '### 2b schema default'
docker exec -i $C kubectl apply -f - < $D/minerset-default.yaml
printf 'ms-default spec.replicas = '
$K get minerset ms-default -n luban716 -o jsonpath='{.spec.replicas}'
echo
echo '### 2c schema validation (expected failure)'
docker exec -i $C kubectl apply -f - < $D/minerset-invalid.yaml
echo "exit=$?"

echo '### 3 patch status without subresource (expected failure)'
$K patch minerset ms-1 -n luban716 --subresource=status --type=merge -p '{"status":{"observedGeneration":1,"ready":3}}'
echo "exit=$?"
$K get minerset ms-1 -n luban716 -o name

echo '### 4 CRD with /status'
docker exec -i $C kubectl apply -f - < $D/crd-with-status.yaml
$K get --raw /apis/apps.luban716.dev/v1
echo '### patch status again'
$K patch minerset ms-1 -n luban716 --subresource=status --type=merge -p '{"status":{"observedGeneration":1,"ready":3}}'
printf 'generation/status.observed/status.ready = '
$K get minerset ms-1 -n luban716 -o jsonpath='{.metadata.generation} {.status.observedGeneration} {.status.ready}'
echo

echo '### 5 admission: ValidatingAdmissionPolicy'
docker exec -i $C kubectl apply -f - < $D/admission.yaml
echo '### delete with protection (expected failure)'
$K delete minerset ms-1 -n luban716
echo "exit=$?"

echo '### reset status for controller'
$K patch minerset ms-1 -n luban716 --subresource=status --type=merge -p '{"status":{"observedGeneration":0,"ready":0}}' >/dev/null
printf 'generation/status.observed/status.ready = '
$K get minerset ms-1 -n luban716 -o jsonpath='{.metadata.generation} {.status.observedGeneration} {.status.ready}'
echo
echo '### 6 controller (Go, via kubectl subprocess)'
cd $D && go run controller.go

echo '### 7 release protection and delete'
$K annotate minerset ms-1 -n luban716 luban716.dev/deletion-protection- >/dev/null
$K delete minerset ms-1 -n luban716
printf 'db residue before: '
echo 'ms-1,pending,2026-12-15' > /root/luban716-verify-20261215/db-residue.txt
cat /root/luban716-verify-20261215/db-residue.txt
echo '### 8 cleaner'
cd $D && go run cleaner.go

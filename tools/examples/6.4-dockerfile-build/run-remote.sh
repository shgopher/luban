#!/bin/bash
# 在远程 Ubuntu 上运行；所有资源只用 luban64/* 自建镜像与 /root/luban64-20261216/ 目录。
set -u
cd /root/luban64-20261216/context || exit 1
MARK='^#[0-9]+ .*(CACHED|DONE|ERROR)|naming to'

echo '=== ENV ==='
uname -a
docker version --format 'client={{.Client.Version}} server={{.Server.Version}}'
go version
printf '%s' '|FROM golang:1.24-alpine' | sha256sum | cut -c1-8

echo '=== PRINCIPLE REMOTE ==='
go run ./principle

echo '=== GOOD BUILD 1 (filtered) ==='
grep -E "$MARK" raw/good-build1-full.txt | tail -15

echo '=== GOOD BUILD 2 (no change) ==='
docker build --progress=plain -f Dockerfile.good -t luban64/good:20261216 . > raw/good-build2-full.txt 2>&1
echo "rc=$?"
grep -E "$MARK" raw/good-build2-full.txt | tail -15

echo '=== GOOD BUILD 3 (source changed, --network=none) ==='
cp main.go /root/luban64-20261216/main.go.orig
printf '\n// v2: one line changed\n' >> main.go
docker build --progress=plain --network=none -f Dockerfile.good -t luban64/good-v2:20261216 . > raw/good-build3-full.txt 2>&1
echo "rc=$?"
grep -E "$MARK" raw/good-build3-full.txt | tail -18
cp /root/luban64-20261216/main.go.orig main.go

echo '=== BAD BUILD 1 ==='
docker build --progress=plain -f Dockerfile.bad -t luban64/bad:20261216 . > raw/bad-build1-full.txt 2>&1
echo "rc=$?"
grep -E "$MARK" raw/bad-build1-full.txt | tail -15

echo '=== BAD BUILD 2 (source changed, --network=none) ==='
printf '\n// v2: one line changed\n' >> main.go
docker build --progress=plain --network=none -f Dockerfile.bad -t luban64/bad-v2:20261216 . > raw/bad-build2-full.txt 2>&1
echo "rc=$?"
grep -E 'ERROR|failed|proxy.golang.org|dial tcp|go: ' raw/bad-build2-full.txt | head -16
cp /root/luban64-20261216/main.go.orig main.go

echo '=== IMAGE SIZES ==='
docker images luban64/good:20261216 --format '{{.Repository}}:{{.Tag}} {{.Size}}'
docker images luban64/bad:20261216 --format '{{.Repository}}:{{.Tag}} {{.Size}}'

echo '=== HISTORY GOOD ==='
docker history --no-trunc --format '{{.CreatedBy}} | {{.Size}}' luban64/good:20261216 | tail -6

echo '=== RUN GOOD ==='
docker run --rm luban64/good:20261216

echo '=== EXPORT GOOD (files) ==='
cid=$(docker create luban64/good:20261216)
docker export "$cid" | tar -tf - | grep -E '(^app$|^etc/ssl/certs/ca-certificates.crt$|zoneinfo|^bin/sh$)' | head -8
docker rm "$cid" > /dev/null

echo '=== BINARY SIZE (native go1.24.5) ==='
go build -o /root/luban64-20261216/app-plain .
go build -ldflags="-s -w" -o /root/luban64-20261216/app-strip .
stat -c '%n %s bytes' /root/luban64-20261216/app-plain /root/luban64-20261216/app-strip

echo '=== SECRET BUILDS ==='
printf '%s' 'LUBAN64_FAKE_TOKEN_DO_NOT_USE' > /root/luban64-20261216/token.txt
docker build --progress=plain -f Dockerfile.secret-bad --build-arg TOKEN=LUBAN64_FAKE_TOKEN_DO_NOT_USE -t luban64/secret-bad:20261216 . > raw/secret-bad-full.txt 2>&1
echo "bad rc=$?"
docker build --progress=plain -f Dockerfile.secret-good --secret id=token,src=/root/luban64-20261216/token.txt -t luban64/secret-good:20261216 . > raw/secret-good-full.txt 2>&1
echo "good rc=$?"
echo '-- bad inspect env --'
docker inspect -f '{{json .Config.Env}}' luban64/secret-bad:20261216
echo '-- bad history token --'
docker history --no-trunc --format '{{.CreatedBy}}' luban64/secret-bad:20261216 | grep -F 'TOKEN' | head -3
echo '-- good inspect env --'
docker inspect -f '{{json .Config.Env}}' luban64/secret-good:20261216
echo '-- good history token --'
docker history --no-trunc --format '{{.CreatedBy}}' luban64/secret-good:20261216 | grep -F 'token' | head -3
echo '-- good image grep fake token count --'
docker inspect luban64/secret-good:20261216 | grep -c 'LUBAN64_FAKE' || true

echo '=== ENTRYPOINT + CMD ==='
docker build --progress=plain -f Dockerfile.entrypoint -t luban64/ep:20261216 . > raw/entrypoint-build.txt 2>&1
echo "build rc=$?"
docker inspect -f 'Entrypoint={{json .Config.Entrypoint}} Cmd={{json .Config.Cmd}}' luban64/ep:20261216
docker run --rm luban64/ep:20261216
docker run --rm luban64/ep:20261216 overridden-by-run
docker run --rm --entrypoint echo luban64/ep:20261216 replaced-binary
docker build --progress=plain -f Dockerfile.shell -t luban64/shell:20261216 . > raw/shell-build.txt 2>&1
docker inspect -f 'Entrypoint={{json .Config.Entrypoint}} Cmd={{json .Config.Cmd}}' luban64/shell:20261216
docker run --rm luban64/shell:20261216

echo '=== DIGESTS ==='
docker inspect -f '{{index .RepoDigests 0}}' golang:1.24-alpine
docker inspect -f '{{index .RepoDigests 0}}' gcr.io/distroless/static-debian12:nonroot
echo '=== DONE ==='

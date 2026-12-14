#!/bin/sh
# 在远程 Linux 上复跑本节的检查器；只创建当前目录内的文件，不改任何既有对象。
set -u
cd /tmp/luban274-review-20261213 || exit 2
printf '$ uname -srm && go version\n'
uname -srm
go version
printf '$ go build -o checker .\n'
go build -o checker . || exit 2
printf '$ ./checker -deps fixtures/principle.deps\n'
./checker -deps fixtures/principle.deps
printf 'rc=%s\n' "$?"
printf '$ ./checker -deps fixtures/principle.deps -dry-run\n'
./checker -deps fixtures/principle.deps -dry-run
printf 'rc=%s\n' "$?"
printf '$ cd production && go list -e -f ... ./...\n'
(cd production && go list -e -f '{{.ImportPath}} {{join .Imports " "}}' ./... > ../fixtures/before.deps)
printf '(written to fixtures/before.deps) rc=%s\n' "$?"
printf '$ ./checker -deps fixtures/before.deps\n'
./checker -deps fixtures/before.deps
printf 'rc=%s\n' "$?"
printf '$ cd production-fixed && go list -e -f ... ./...\n'
(cd production-fixed && go list -e -f '{{.ImportPath}} {{join .Imports " "}}' ./... > ../fixtures/after.deps)
printf '(written to fixtures/after.deps) rc=%s\n' "$?"
printf '$ ./checker -deps fixtures/after.deps\n'
./checker -deps fixtures/after.deps
printf 'rc=%s\n' "$?"
printf '$ ./checker -deps fixtures/nope.deps\n'
./checker -deps fixtures/nope.deps
printf 'rc=%s\n' "$?"
printf '$ ./checker\n'
./checker
printf 'rc=%s\n' "$?"

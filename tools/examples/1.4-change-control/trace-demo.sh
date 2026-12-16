#!/bin/sh
# 可复跑的需求追溯小仓库：只创建指定目录与两个提交，不删除任何既有对象。
set -eu
D=${1:-/tmp/luban14-trace-demo}
mkdir -p "$D"
cd "$D"
git init -q
git config user.name 'Luban Demo'
git config user.email 'demo@example.invalid'
if ! git log --format=%s --grep='REQ-1042 发票税号校验' | grep -q .; then
  printf 'package invoice\n' > validate.go
  GIT_AUTHOR_DATE='2026-10-28T09:00:00+0800' GIT_COMMITTER_DATE='2026-10-28T09:00:00+0800' git add validate.go
  GIT_AUTHOR_DATE='2026-10-28T09:00:00+0800' GIT_COMMITTER_DATE='2026-10-28T09:00:00+0800' git commit -qm 'REQ-1042 发票税号校验：接入税务校验接口'
fi
if ! git log --format=%s --grep='REQ-1042 补 6 条用例' | grep -q .; then
  printf 'package invoice\n\nfunc TestTaxNo() {}\n' > validate_test.go
  GIT_AUTHOR_DATE='2026-10-28T10:00:00+0800' GIT_COMMITTER_DATE='2026-10-28T10:00:00+0800' git add validate_test.go
  GIT_AUTHOR_DATE='2026-10-28T10:00:00+0800' GIT_COMMITTER_DATE='2026-10-28T10:00:00+0800' git commit -qm 'REQ-1042 补 6 条用例，覆盖超时与降级'
fi
git --version
echo '--- reverse: git log --oneline --grep="REQ-1042" ---'
git log --oneline --grep='REQ-1042'
echo '--- forward: git log --oneline -- validate.go ---'
git log --oneline -- validate.go

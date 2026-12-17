#!/bin/sh
# 生产版：真实 Go 工作区 + 真实 git 稀疏检出。参数：一个全新的工作目录。
set -u
WORK="$1"
mkdir -p "$WORK" || exit 9
cd "$WORK" || exit 9
mkdir -p services/a services/b .github docs

printf 'module example.com/mono/a\n\ngo 1.24\n' > services/a/go.mod
printf 'package a\n\nfunc Hello() string { return "a-ok" }\n' > services/a/a.go
printf 'module example.com/mono/b\n\ngo 1.24\n\nrequire example.com/mono/a v0.0.0\n' > services/b/go.mod
printf 'package b\n\nimport "example.com/mono/a"\n\nfunc Call() string { return a.Hello() }\n' > services/b/b.go
printf 'package b\n\nimport "testing"\n\nfunc TestCall(t *testing.T) { if Call() != "a-ok" { t.Fatal("bad") } }\n' > services/b/b_test.go
printf '/services/a/ @org/platform\n/services/b/ @org/team-b\n* @org/backend\n' > .github/CODEOWNERS
printf 'demo docs\n' > docs/readme.md

git init -q
git config user.email demo@example.com
git config user.name demo
git add -A
git commit -qm init

echo "== ENV =="
echo "GO=$(go version)"
echo "GIT=$(git --version)"
echo "== 1 建工作区：两个模块互相可见 =="
go work init ./services/a ./services/b
echo "MODULES=$(cd services/a && go list -m | tr '\n' ',' | sed 's/,$//') | $(cd services/b && go list -m | tr '\n' ',' | sed 's/,$//')"
echo "== 2 一次构建覆盖两模块 =="
go build ./services/a/... ./services/b/... 2>&1
echo "BUILD_EXIT=$?"
echo "== 3 失败路径A：关掉工作区，B 模块找不到 A =="
(cd services/b && GOWORK=off go build ./... 2>&1; echo "EXIT=$?")
echo "== 4 稀疏检出：只取 services/a =="
git clone -q "file://$WORK" clone
cd clone || exit 9
git sparse-checkout init --cone
git sparse-checkout set services/a
echo "SPARSE_LIST=$(git sparse-checkout list | tr '\n' ' ')"
echo "CHECKED_OUT=$(find . -path ./.git -prune -o -type f -print | LC_ALL=C sort | tr '\n' ' ')"
echo "== 5 失败路径B：没检出的目录，源码根本不在工作区 =="
(cat services/b/b.go 2>&1; rc=$?; printf '\n'; echo "EXIT=$rc")
echo "== 6 可退：把 B 加回来，再整体关掉稀疏 =="
git sparse-checkout add services/b
cat services/b/b.go 2>&1
echo "ADD_BACK_EXIT=$?"
git sparse-checkout disable
echo "AFTER_DISABLE=$(find . -path ./.git -prune -o -type f -print | LC_ALL=C sort | tr '\n' ' ')"

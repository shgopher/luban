#!/bin/sh
# 在远程 Ubuntu 上执行：把本目录挂进 Go 容器，跑原理版与生产版，输出真实回显。
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
IMG=golang:1.24-bookworm

echo "===== 环境与镜像 ====="
docker version --format 'docker: {{.Server.Version}}'
docker run --rm "$IMG" sh -c 'go version; git --version'

echo
echo "===== 原理版：覆盖率与门禁 ====="
docker run --rm -v "$HERE:/src:ro" -w /work "$IMG" sh -c '
  set -eu
  mkdir -p /work/cover
  cp -r /src/principle/. /work/cover/
  cd /work/cover
  echo "--- go test -coverprofile=cover.out . ---"
  go test -coverprofile=cover.out .
  echo "--- go tool cover -func=cover.out ---"
  go tool cover -func=cover.out
  echo "--- go run ./cmd/covergate 80 ---"
  go run ./cmd/covergate 80 || echo "rc=$?"
  echo "--- 补两个分支用例 ---"
  cp /src/extra/branch_test.go ./branch_test.go
  go test -coverprofile=cover.out .
  go run ./cmd/covergate 80 || echo "rc=$?"
  echo "--- 变异体数值 ---"
  go run ./mutation
'

echo
echo "===== 生产版：diff 覆盖门禁 ====="
docker run --rm -v "$HERE:/src:ro" -w /work "$IMG" sh -c '
  set -eu
  mkdir -p /work
  cp -r /src/verify/. /work/
  cd /work
  git init -q
  git config user.email gate@example.com
  git config user.name gate
  cat > pricing.go <<EOF
package cover

func Shipping(fee int, vip bool) int {
	if vip {
		return 0
	}
	return fee
}
EOF
  cat > pricing_test.go <<EOF
package cover

import "testing"

func TestVip(t *testing.T) {
	if got := Shipping(30, true); got != 0 {
		t.Fatal(got)
	}
}
EOF
  git add .
  git commit -qm base
  cat >> pricing.go <<EOF

func Rush(fee int, rush bool) int {
	if rush {
		return fee * 2
	}
	return fee
}
EOF
  git add .
  git commit -qm "add rush branch"
  git diff -U0 HEAD~1 HEAD -- "*.go" > diff.patch
  echo "--- git diff -U0 HEAD~1 HEAD -- '*.go' ---"
  cat diff.patch
  echo "--- go test -covermode=atomic -coverprofile=cover.out . ---"
  go test -covermode=atomic -coverprofile=cover.out .
  echo "--- go tool cover -func=cover.out | tail -1 ---"
  go tool cover -func=cover.out | tail -1
  echo "--- 新增代码门禁（未补测试，应 FAIL） ---"
  go run ./cmd/diffgate -profile cover.out -diff diff.patch -prefix example.com/coverdemo/ -min 80 || echo "rc=$?"
  echo "--- 补上新增分支测试 ---"
  cat >> pricing_test.go <<EOF

func TestRush(t *testing.T) {
	if got := Shipping(30, false); got != 30 {
		t.Fatal(got)
	}
	if got := Rush(30, true); got != 60 {
		t.Fatal(got)
	}
	if got := Rush(30, false); got != 30 {
		t.Fatal(got)
	}
}
EOF
  go test -covermode=atomic -coverprofile=cover.out .
  echo "--- 新增代码门禁（补测后，应 PASS） ---"
  go run ./cmd/diffgate -profile cover.out -diff diff.patch -prefix example.com/coverdemo/ -min 80 || echo "rc=$?"
  echo "--- 失败路径一：路径前缀写错，必须 fail closed ---"
  go run ./cmd/diffgate -profile cover.out -diff diff.patch -prefix wrong/ -min 80 || echo "rc=$?"
  echo "--- 可退：report-only 只报告、不返回失败码 ---"
  go run ./cmd/diffgate -profile cover.out -diff diff.patch -prefix wrong/ -min 80 -report-only; echo "rc=$?"
  echo "--- 回滚这次提交 ---"
  git revert --no-edit HEAD >/dev/null
  git log --oneline -2
'

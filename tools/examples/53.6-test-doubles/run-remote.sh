#!/bin/sh
# 53.6 示例区的远程验证编排（在远程 Ubuntu 上执行）。
# 用法：sh run-remote.sh
# 只写代码到 /root/luban536-20261216/，容器全部 --rm，不删除任何既有内容。
set +e
BASE=/root/luban536-20261216

echo "===== [1] 原理版：go run ====="
cd "$BASE/principle" && go run main.go
echo "RC=$?"

echo "===== [2] 生产版默认：go test -v ./... ====="
cd "$BASE/production" && go mod tidy >/dev/null 2>&1 && go test -v ./...
echo "RC=$?"

echo "===== [3] 生产版默认：go test -cover ./... ====="
cd "$BASE/production" && go test -cover ./...
echo "RC=$?"

echo "===== [4] refactor 全量：go test -tags refactor -v ./...（预期 mock 红）====="
cd "$BASE/production" && go test -tags refactor -v ./...
echo "RC=$?"

echo "===== [5] refactor 下只跑 fake（预期绿）====="
cd "$BASE/production" && go test -tags refactor -v -run 'TestPay_WithFake|TestPay_StoreDown' ./...
echo "RC=$?"

echo "===== [6] refactor 下只跑 mock（预期红）====="
cd "$BASE/production" && go test -tags refactor -v -run 'TestPay_WithMock' ./...
echo "RC=$?"

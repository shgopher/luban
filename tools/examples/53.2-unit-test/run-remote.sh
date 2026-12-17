#!/bin/sh
# Runs every documented path and prints RC markers. Meant to be run inside the
# uploaded folder on the remote Ubuntu host (works in golang container too).
set +e
echo "===== 1. principle: go run ====="
go run principle/main.go; echo "[RC=$?]"
cd production

echo "===== 2. production: go test ./... (green) ====="
go test ./...; echo "[RC=$?]"

echo "===== 3. production: go test -v ./... (verbose subtests) ====="
go test -v ./...; echo "[RC=$?]"

echo "===== 4. production: go test -cover ./... ====="
go test -cover ./...; echo "[RC=$?]"

echo "===== 5. failure path: broken tag, single case ====="
go test -tags broken -v -run 'TestParseAmount/负数' ./...; echo "[RC=$?]"

echo "===== 6. failure path: broken tag, all cases ====="
go test -tags broken ./...; echo "[RC=$?]"

echo "===== 7. fuzz crash: fuzzbug tag, FuzzFirstByte 6s ====="
go test -tags fuzzbug -run='^$' -fuzz=FuzzFirstByte -fuzztime=6s ./...; echo "[RC=$?]"

echo "===== 8. rollback: rebuild fuzz seeds corpus, green again ====="
go test ./...; echo "[RC=$?]"

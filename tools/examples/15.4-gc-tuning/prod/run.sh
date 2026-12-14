#!/bin/sh
# 用法：sh run.sh local  或  sh run.sh remote
# 所有回显原样落在 ../raw/，不在仓库里保存编译产物。
set -eu
cd "$(dirname "$0")"
tag="${1:-local}"
mkdir -p ../raw
go build -o ./gcpacer main.go

run() {
  name="$1"
  shift
  env "$@" GOMAXPROCS=2 GODEBUG=gctrace=1 ./gcpacer >"../raw/${name}-${tag}.out" 2>"../raw/${name}-${tag}.err"
  printf '%s  stdout: ' "${name}"
  tr '\n' ' ' <"../raw/${name}-${tag}.out"
  printf '\n'
}

run baseline GOGC=100
run gogc50 GOGC=50
run gogc200 GOGC=200
run off GOGC=off
run offlimit GOGC=off GOMEMLIMIT=20MiB
run lowlimit LIVE_MIB=8 CHURN=20 GOMEMLIMIT=4MiB

# 失败路径 1：GOMEMLIMIT 写法不合法，runtime 启动即 fatal。
set +e
env GOMEMLIMIT=bogus GOMAXPROCS=2 ./gcpacer >"../raw/bad-limit-${tag}.out" 2>"../raw/bad-limit-${tag}.err"
rc=$?
set -e
printf 'badlimit exit=%s stderr_first=' "${rc}"
head -2 "../raw/bad-limit-${tag}.err" | tr '\n' ' '
printf '\n'

# 可退：恢复默认 GOGC、去掉 GOMEMLIMIT 再跑一次。
run rollback GOGC=100 CHURN=20

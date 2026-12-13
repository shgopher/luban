#!/bin/sh
# 在远程 Linux 上复跑；只写入当前目录，不删除任何文件。
set -u
cd /root/luban296-review-20261213 || exit 9
mkdir -p bin raw

{
  echo '$ uname -a'
  uname -a
  echo '$ go version'
  go version
  echo '$ cat /etc/os-release | head -3'
  cat /etc/os-release | head -3
} > raw/linux-env.txt 2>&1

go build -o bin/principle ./principle
go build -o bin/health ./production

echo '$ ./bin/principle' > raw/principle-linux.txt
./bin/principle >> raw/principle-linux.txt 2>&1

echo '$ ./bin/health -wall production/wall.tsv' > raw/production-strict-linux.txt
./bin/health -wall production/wall.tsv >> raw/production-strict-linux.txt 2>&1
echo "exit=$?" >> raw/production-strict-linux.txt

echo '$ ./bin/health -wall production/wall.tsv -dry-run' > raw/production-dryrun-linux.txt
./bin/health -wall production/wall.tsv -dry-run >> raw/production-dryrun-linux.txt 2>&1
echo "exit=$?" >> raw/production-dryrun-linux.txt

echo '$ ./bin/health -wall production/not-exist.tsv' > raw/production-missing-linux.txt
./bin/health -wall production/not-exist.tsv >> raw/production-missing-linux.txt 2>&1
echo "exit=$?" >> raw/production-missing-linux.txt

echo '$ ./bin/health -wall production/bad-wall.tsv' > raw/production-badwall-linux.txt
./bin/health -wall production/bad-wall.tsv >> raw/production-badwall-linux.txt 2>&1
echo "exit=$?" >> raw/production-badwall-linux.txt

echo 'remote run finished'

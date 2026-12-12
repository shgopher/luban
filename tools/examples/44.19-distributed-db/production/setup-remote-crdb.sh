#!/bin/sh
# 远程 Linux 上部署 CockroachDB v24.3.5（在远程 shell 里执行，凭证由使用者自行提供）。
# 二进制下载动线：https://binaries.cockroachdb.com/cockroach-v24.3.5.linux-amd64.tgz
set -e

mkdir -p /root/luban4419/crdb
curl -fsSL https://binaries.cockroachdb.com/cockroach-v24.3.5.linux-amd64.tgz \
  | tar -xz -C /root/luban4419/crdb --strip-components=1
/root/luban4419/crdb/cockroach version | head -3

systemd-run --unit=luban4419-crdb \
  --description="luban 44.19 CockroachDB lab" \
  --property=Restart=on-failure \
  /root/luban4419/crdb/cockroach start-single-node \
  --insecure \
  --listen-addr=127.0.0.1:26270 \
  --http-addr=127.0.0.1:8083 \
  --store=/root/luban4419/crdb-data \
  --max-sql-memory=128MiB --cache=64MiB

systemctl is-active luban4419-crdb
# 验证：/root/luban4419/client -mode crdb -dsn 'postgresql://root@127.0.0.1:26270/defaultdb?sslmode=disable'
# 本脚本不删除远程任何对象；服务暂停命令 systemctl stop luban4419-crdb 需使用者自行决定是否执行。

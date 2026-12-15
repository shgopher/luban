#!/usr/bin/env bash
# 10.0 生产版：在 Ubuntu 24.04 Linux 上从零起 MinIO，跑通闭环，然后清理。
# 用法：sudo bash run.sh  （需要 github.com 可达、9000/9001 空闲）
set -euo pipefail
MINIO_VER=RELEASE.2025-09-07T16-13-09Z
MC_VER=RELEASE.2025-08-13T08-35-41Z
WORK=${WORK:-/opt/minio-demo10}
mkdir -p "$WORK"
cd "$WORK"

echo '### 1 装：下载固定版本 + SHA256 校验'
for spec in \
  "minio|https://github.com/minio/minio/releases/download/$MINIO_VER/minio.linux-amd64.$MINIO_VER" \
  "mc|https://github.com/minio/mc/releases/download/$MC_VER/mc.linux-amd64.$MC_VER"; do
  name="${spec%%|*}"; url="${spec#*|}"
  [ -x "$name" ] || curl -fsSL --noproxy '*' -o "$name" "$url"
  curl -fsSL --noproxy '*' -o "$name.sha256sum" "$url.sha256sum"
  pub=$(awk '{print $1}' "$name.sha256sum"); act=$(sha256sum "$name" | awk '{print $1}')
  echo "$name published: $pub"; echo "$name actual:    $act"
  [ "$pub" = "$act" ] || { echo "$name checksum: FAIL"; exit 1; }
  echo "$name checksum: PASS"; chmod +x "$name"
done
./minio --version | head -1; ./mc --version | head -1

echo '### 2 起：防止用默认弱口令'
export MINIO_ROOT_USER=demo1user MINIO_ROOT_PASSWORD='Demo1Pass!2026'
mkdir -p data log
nohup ./minio server "$WORK/data" --console-address ':9001' --address ':9000' > log/server.log 2>&1 &
echo $! > log/pid
for _ in $(seq 1 10); do curl -fsS --noproxy '*' -m 2 http://127.0.0.1:9000/minio/health/live >/dev/null 2>&1 && break; sleep 1; done
curl -sS --noproxy '*' -o /dev/null -w 'health HTTP=%{http_code}\n' http://127.0.0.1:9000/minio/health/live

echo '### 3 连 + 建桶'
./mc alias set local http://127.0.0.1:9000 "$MINIO_ROOT_USER" "$MINIO_ROOT_PASSWORD"
./mc mb local/photo-backup
./mc ls local

echo '### 3b 三条失败路径：看报错原文'
./mc alias set badalias http://127.0.0.1:9000 demo1user 'WrongPass!2026' 2>&1 | head -1 || true
./mc mb local/BadBucketName 2>&1 | head -1 || true
./mc alias set offline http://127.0.0.1:9999 demo1user "$MINIO_ROOT_PASSWORD" 2>&1 | head -1 || true

echo '### 4 验：上传下载 / 分片 / 预签名 / 生命周期'
printf 'hello minio from remote linux\n' > note.txt
./mc cp note.txt local/photo-backup/demo-note.txt
./mc ls local/photo-backup
./mc cat local/photo-backup/demo-note.txt
dd if=/dev/urandom of=big.bin bs=1M count=25 status=none
./mc cp big.bin local/photo-backup/big.bin
./mc stat local/photo-backup/big.bin | grep ETag
share=$(./mc share download --expire 1h local/photo-backup/demo-note.txt)
url=$(echo "$share" | awk '/^Share:/ {print $2}')
curl -sS --noproxy '*' "$url" && echo
bad=$(echo "$url" | sed 's/X-Amz-Signature=./X-Amz-Signature=0/')
curl -sS --noproxy '*' -o /dev/null -w 'tampered HTTP=%{http_code}\n' "$bad"
./mc ilm rule add --expire-days 7 --prefix tmp/ local/photo-backup
./mc ilm rule ls local/photo-backup | tail -3

echo '### 5 退：删桶停服务'
./mc rb --force local/photo-backup
kill "$(cat log/pid)" 2>/dev/null || true
sleep 1
curl -sS --noproxy '*' -o /dev/null -w 'after-stop HTTP=%{http_code}\n' http://127.0.0.1:9000/minio/health/live || true
echo DONE

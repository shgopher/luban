#!/usr/bin/env bash
# 10.8 生产版：在远程 Ubuntu 24.04.1 上用钉死版本的 MinIO + curl SigV4
# 演示分片上传的可见性窗口：未 CompleteMultipartUpload 时 GET 是 404，
# Complete 之后才是 200；再做两条真实失败路径，最后只停自己启动的进程。
# 用法：bash run.sh（需要 github.com 可达、19002/19003 空闲）
# 本脚本只创建自己的目录/桶/对象，不删除远程任何既有数据。
set -euo pipefail

MINIO_DATE=2025-09-07T16-13-09Z
MC_DATE=2025-08-13T08-35-41Z
MINIO_VER=RELEASE.$MINIO_DATE
MC_VER=RELEASE.$MC_DATE
W=/root/luban108-design-20261214
URL=http://127.0.0.1:19002
KEY=report-$(date +%s).txt   # 每次新 key，避免上一次的对象让 404 路径失真
export MINIO_ROOT_USER=demo108user MINIO_ROOT_PASSWORD='Nowc4Smua!1408'

mkdir -p "$W/data" "$W/log"
cd "$W"

echo '### 0 版本钉死 + SHA256 校验'
for spec in \
  "minio|https://github.com/minio/minio/releases/download/$MINIO_VER/minio.linux-amd64.RELEASE.$MINIO_DATE" \
  "mc|https://github.com/minio/mc/releases/download/$MC_VER/mc.linux-amd64.RELEASE.$MC_DATE"; do
  name="${spec%%|*}"; url="${spec#*|}"
  [ -x "$name" ] || curl -fsSL --noproxy '*' -o "$name" "$url"
  [ -f "$name.sha256sum" ] || curl -fsSL --noproxy '*' -o "$name.sha256sum" "$url.sha256sum"
  pub=$(awk '{print $1}' "$name.sha256sum"); act=$(sha256sum "$name" | awk '{print $1}')
  echo "$name published: $pub"
  echo "$name actual:    $act"
  [ "$pub" = "$act" ] || { echo "$name checksum FAIL"; exit 1; }
  echo "$name checksum PASS"; chmod +x "$name"
done
./minio --version | sed -n '1p'
./mc --version | sed -n '1p'
curl --version | sed -n '1p'

echo '### 1 起：非默认口令 + 健康检查'
nohup ./minio server "$W/data" --address ':19002' --console-address ':19003' > log/server.log 2>&1 &
pid=$!
echo "$pid" > log/pid
for _ in $(seq 1 15); do
  curl -fsS --noproxy '*' -m 2 "$URL/minio/health/live" >/dev/null 2>&1 && break
  sleep 1
done
curl -sS --noproxy '*' -o /dev/null -w 'health HTTP=%{http_code}\n' "$URL/minio/health/live"

echo '### 2 连：别名 + 建桶'
./mc alias set local "$URL" "$MINIO_ROOT_USER" "$MINIO_ROOT_PASSWORD"
./mc mb --ignore-existing local/design108
./mc ls local

aws() {
  curl -sS --noproxy '*' --aws-sigv4 'aws:amz:us-east-1:s3' \
    --user "$MINIO_ROOT_USER:$MINIO_ROOT_PASSWORD" "$@"
}

echo '### 3 先写数据：CreateMultipartUpload + UploadPart'
resp=$(aws -X POST -sS "$URL/design108/$KEY?uploads" | tr -d '\n')
uploadId=$(printf '%s' "$resp" | sed -n 's:.*<UploadId>\(.*\)</UploadId>.*:\1:p')
echo "uploadId prefix: ${uploadId:0:16}... (完整值每次不同)"
etag=$(aws -X PUT -sS -D - -o /dev/null --data-binary 'hello ' \
  "$URL/design108/$KEY?partNumber=1&uploadId=$uploadId" \
  | tr -d '\r' | awk 'tolower($1)=="etag:" {gsub(/"/, "", $2); print $2}')
echo "part1 ETag: $etag"
derived=$(printf '%s' "$etag" | xxd -r -p | md5sum | awk '{print $1}')
echo "derived object ETag: ${derived}-1"

echo '### 4 元数据未提交：GET 返回 404 NoSuchKey'
aws -sS -w '\nHTTP=%{http_code}\n' "$URL/design108/$KEY" \
  | grep -E '<Code>|<Key>|HTTP=' || true

echo '### 5 失败路径 A：用错误 ETag 完成，400 InvalidPart，对象仍不可见'
aws -X POST -sS -H 'Content-Type: application/xml' \
  --data-binary '<CompleteMultipartUpload><Part><PartNumber>1</PartNumber><ETag>deadbeef</ETag></Part></CompleteMultipartUpload>' \
  -w '\nHTTP=%{http_code}\n' "$URL/design108/$KEY?uploadId=$uploadId" \
  | grep -E '<Code>|<Message>|HTTP=' || true
aws -sS -o /dev/null -w 'GET after bad complete HTTP=%{http_code}\n' "$URL/design108/$KEY"

echo '### 6 后提交元数据：正确 ETag 完成上传'
aws -X POST -sS -H 'Content-Type: application/xml' \
  --data-binary "<CompleteMultipartUpload><Part><PartNumber>1</PartNumber><ETag>$etag</ETag></Part></CompleteMultipartUpload>" \
  -w '\nHTTP=%{http_code}\n' "$URL/design108/$KEY?uploadId=$uploadId" \
  | grep -E '<ETag>|HTTP=' || true

echo '### 7 提交后可读：200 + 真实字节'
aws -sS -D - "$URL/design108/$KEY" | tr -d '\r' | grep -Ei '^HTTP/|^ETag:|^Content-Length:' || true
printf 'GET body: ['; ./mc cat "local/design108/$KEY"; printf ']\n'
./mc stat "local/design108/$KEY" | grep -E 'Name|Size|ETag'

echo '### 8 失败路径 B：匿名 GET 被拒绝（私有桶）'
curl -sS --noproxy '*' -w '\nHTTP=%{http_code}\n' "$URL/design108/$KEY" \
  | grep -E '<Code>|<Message>|HTTP=' || true

echo '### 9 失败路径 C：桶名不合法（S3 语义的命名边界）'
./mc mb local/Bad_Name 2>&1 | sed -n '1,3p' || true

echo '### 10 可退：只停本脚本启动的服务，桶与对象保留在原地'
kill "$pid" 2>/dev/null || true
echo "stopped pid=$pid; bucket design108 and objects were NOT deleted"
echo DONE

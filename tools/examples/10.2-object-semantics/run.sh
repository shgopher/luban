#!/usr/bin/env bash
# 10.2 生产版：在 Ubuntu 24.04 上用固定版本 MinIO + mc + curl SigV4 跑通五条 S3 语义。
# 用法：bash run.sh（需要 github.com 可达、19000/19001 空闲）
# 本脚本只创建自己的目录/桶/对象；结束时只停止自己启动的进程，不删除任何既有数据。
set -euo pipefail

MINIO_DATE=2025-09-07T16-13-09Z
MC_DATE=2025-08-13T08-35-41Z
MINIO_VER=RELEASE.$MINIO_DATE
MC_VER=RELEASE.$MC_DATE
W=/root/luban102-sem-20261214
URL=http://127.0.0.1:19000
export MINIO_ROOT_USER=demo1user MINIO_ROOT_PASSWORD='Demo1Pass!2026'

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
./minio --version | head -1
./mc --version | head -1
curl --version | head -1

echo '### 1 起：非默认口令 + 健康检查'
nohup ./minio server "$W/data" --address ':19000' --console-address ':19001' > log/server.log 2>&1 &
pid=$!
echo "$pid" > log/pid
for _ in $(seq 1 15); do
  curl -fsS --noproxy '*' -m 2 "$URL/minio/health/live" >/dev/null 2>&1 && break
  sleep 1
done
curl -sS --noproxy '*' -o /dev/null -w 'health HTTP=%{http_code}\n' "$URL/minio/health/live"

echo '### 2 连：设置别名 + 建桶'
./mc alias set local "$URL" "$MINIO_ROOT_USER" "$MINIO_ROOT_PASSWORD"
./mc mb --ignore-existing local/sem102
./mc ls local

# curl 的 SigV4：用 --aws-sigv4 让 curl 按 S3 规则给请求签名，--user 给账号密码。
aws() {
  curl -sS --noproxy '*' --aws-sigv4 'aws:amz:us-east-1:s3' \
    --user "$MINIO_ROOT_USER:$MINIO_ROOT_PASSWORD" "$@"
}

echo '### 3 PUT 整份替换（同一个 key 写两次）'
printf 'hello\n' > small.txt
./mc cp small.txt local/sem102/note.txt
./mc stat local/sem102/note.txt | grep -E 'Name|Size|ETag'
printf 'world\n' > small2.txt
./mc cp small2.txt local/sem102/note.txt
./mc stat local/sem102/note.txt | grep -E 'Name|Size|ETag'
./mc cat local/sem102/note.txt

echo '### 4 条件写：不存在才创建（412 与 200）'
aws -X PUT -H 'If-None-Match: *' --data-binary 'first' \
  -w '\nHTTP=%{http_code}\n' "$URL/sem102/lock"
aws -X PUT -H 'If-None-Match: *' --data-binary 'second' \
  -w '\nHTTP=%{http_code}\n' "$URL/sem102/lock"
aws -X GET -o /dev/null -w 'GET lock HTTP=%{http_code}\n' "$URL/sem102/lock"

echo '### 5 ETag：整份 MD5 与分片 ETag'
head -c 16777216 /dev/zero | tr '\0' 'a' > part-a.bin
head -c 8388608 /dev/zero | tr '\0' 'b' > part-b.bin
cat part-a.bin part-b.bin > big.bin
pa=$(md5sum part-a.bin | awk '{print $1}')
pb=$(md5sum part-b.bin | awk '{print $1}')
derived=$(printf '%s%s' "$pa" "$pb" | xxd -r -p | md5sum | awk '{print $1}')
echo "whole file md5: $(md5sum big.bin | awk '{print $1}')"
echo "part-a md5: $pa"
echo "part-b md5: $pb"
echo "derived ETag: ${derived}-2"
./mc cp big.bin local/sem102/big.bin
./mc stat local/sem102/big.bin | grep -E 'Name|Size|ETag'

echo '### 6 list 分页：按 key 字典序，每页 2 个'
for k in 1 2 3 4 5; do printf 'v%s\n' "$k" > "p-$k.txt"; ./mc cp "p-$k.txt" "local/sem102/p/k$k"; done
aws --get -sS "$URL/sem102" --data-urlencode 'list-type=2' --data-urlencode 'prefix=p/' \
  --data-urlencode 'max-keys=2' | grep -E '<Key>|<IsTruncated>|<NextContinuationToken>' || true
token=$(aws --get -sS "$URL/sem102" --data-urlencode 'list-type=2' --data-urlencode 'prefix=p/' \
  --data-urlencode 'max-keys=2' | sed -n 's:.*<NextContinuationToken>\(.*\)</NextContinuationToken>.*:\1:p')
[ -n "$token" ] && echo 'page1 token: captured' || echo 'page1 token: missing'
aws --get -sS "$URL/sem102" --data-urlencode 'list-type=2' --data-urlencode 'prefix=p/' \
  --data-urlencode 'max-keys=2' --data-urlencode "continuation-token=$token" \
  | grep -E '<Key>|<IsTruncated>|<NextContinuationToken>' || true
token2=$(aws --get -sS "$URL/sem102" --data-urlencode 'list-type=2' --data-urlencode 'prefix=p/' \
  --data-urlencode 'max-keys=2' --data-urlencode "continuation-token=$token" \
  | sed -n 's:.*<NextContinuationToken>\(.*\)</NextContinuationToken>.*:\1:p')
if [ -n "$token2" ]; then
  aws --get -sS "$URL/sem102" --data-urlencode 'list-type=2' --data-urlencode 'prefix=p/' \
    --data-urlencode 'max-keys=2' --data-urlencode "continuation-token=$token2" \
    | grep -E '<Key>|<IsTruncated>|<NextContinuationToken>' || true
fi

echo '### 7 DELETE 幂等 + HEAD 404'
aws -X DELETE -o /dev/null -w 'delete#1 HTTP=%{http_code}\n' "$URL/sem102/lock"
aws -X DELETE -o /dev/null -w 'delete#2 HTTP=%{http_code}\n' "$URL/sem102/lock"
aws -I -o /dev/null -w 'HEAD after delete HTTP=%{http_code}\n' "$URL/sem102/lock"

echo '### 8 可退：停止本脚本启动的服务（没有删除桶/对象）'
kill "$pid" 2>/dev/null || true
echo "stopped pid=$pid"
echo DONE

#!/usr/bin/env bash
# 46.6 生产版三：全链路删除演示
# MySQL 用 Docker（mysql:8.0，端口 3467）；对象存储用本地 MinIO 进程（端口 9004）。
# 七步：
#   A 干跑（旧地图）→ B 真删（旧地图，漏了 search_index）→ C 复查抓残留
#   → D 修地图幂等重跑 → E 桶名写错的失败路径（partial 凭证）→ F 补跑 → G 收尾核对
set -euo pipefail

PORT=${PORT:-3467}
S3PORT=${S3PORT:-9004}
C=${C:-m466-mysql2}
HERE=$(cd "$(dirname "$0")" && pwd)
BIN=${BIN:-${HERE}/../.cache/bin}
MC=${BIN}/mc
MINIODIR=${HERE}/../.cache/minio-purge
MYSQL="mysql -h127.0.0.1 -P${PORT} -uroot -proot123"

mkdir -p "$(dirname "$MINIODIR")"
echo "[46.6-purge] 清理旧容器/进程"
docker rm -f ${C} >/dev/null 2>&1 || true
pkill -f "minio server $MINIODIR" 2>/dev/null || true
rm -rf "$MINIODIR"

echo "[46.6-purge] 起 MySQL（Docker，端口 ${PORT}）与 MinIO（本地进程，端口 ${S3PORT}）"
docker run -d --name ${C} -p ${PORT}:3306 -e MYSQL_ROOT_PASSWORD=root123 mysql:8.0 >/dev/null
"${BIN}/minio" server "$MINIODIR" --address ":${S3PORT}" --console-address ":$((S3PORT + 1))" >/tmp/m466-purge-minio.log 2>&1 &
MINIO_PID=$!
trap 'kill ${MINIO_PID} 2>/dev/null || true; docker rm -f ${C} >/dev/null 2>&1 || true' EXIT

ok=0
for i in $(seq 1 60); do
  if ${MYSQL} -e 'SELECT 1' >/dev/null 2>&1; then
    ok=$((ok + 1)); [ ${ok} -ge 3 ] && break
  else
    ok=0
  fi
  sleep 2
done
[ ${ok} -ge 3 ] || { echo "MySQL 未就绪"; exit 1; }
sleep 3

"${MC}" alias set purge http://127.0.0.1:${S3PORT} minioadmin minioadmin >/dev/null

echo "[46.6-purge] 建库造数 + 上传用户对象"
${MYSQL} < ${HERE}/sql/01_seed.sql
"${MC}" mb purge/user-uploads >/dev/null
put() { printf '%s' "$2" | "${MC}" pipe "purge/user-uploads/$1"; }
put "user/42/avatar.png"        "PNG-PLACEHOLDER avatar of user 42"
put "user/42/docs/contract.pdf" "PDF-PLACEHOLDER contract of user 42"
put "user/42/logs/app.log"      "log line of user 42"
put "user/43/avatar.png"        "PNG-PLACEHOLDER avatar of user 43"
echo "== 桶里的对象 =="
"${MC}" ls --recursive purge/user-uploads

echo; echo "=========== A. 干跑：旧地图（漏了搜索索引），只列计划 ==========="
(cd ${HERE} && go run . -user 42 -dry-run -map map-v1-missing.json)
echo "(exit=$?)"

echo; echo "=========== B. 真删：旧地图执行完，程序报告一切正常 exit=0 ==========="
(cd ${HERE} && set +e; go run . -user 42 -map map-v1-missing.json; echo "(exit=$?)")

echo; echo "=========== C. 合规复查：不信任报告，直接数库 ==========="
${MYSQL} < ${HERE}/sql/40_residual_check.sql

echo; echo "=========== D. 修地图（补上 search_index），幂等重跑 ==========="
(cd ${HERE} && go run . -user 42 -map map.json)
echo "(exit=$?)"

${MYSQL} < ${HERE}/sql/40_residual_check.sql

echo; echo "=========== E. 失败路径：地图把桶名写错（partial 凭证） ==========="
(cd ${HERE} && set +e; go run . -user 43 -map map-bad-bucket.json; echo "(exit=$?)")

echo; echo "=========== F. 幂等补跑：桶名修对，把 E 没删完的补上 ==========="
(cd ${HERE} && go run . -user 43 -map map.json)
echo "(exit=$?)"

echo; echo "=========== G. 收尾核对：库里 42、43 都是 0，桶里对象清空，凭证 4 条 ==========="
${MYSQL} < ${HERE}/sql/40_residual_check.sql
echo "== 桶里剩余对象（应为空）=="
"${MC}" ls --recursive purge/user-uploads || true

echo; echo "[46.6-purge] 完成（MySQL 容器与 MinIO 进程由 trap 清理）"

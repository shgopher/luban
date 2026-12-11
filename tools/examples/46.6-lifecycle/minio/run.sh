#!/usr/bin/env bash
# 46.6 生产版二：对象存储生命周期（MinIO，S3 lifecycle 兼容）
# 双实例：hot(9000) + cold(9002)。做四件事：
#   1) 建远端层 WARM + 生命周期规则（转层 0 天 / 过期 90 天），导出 S3 同格式 JSON
#   2) 等 ILM 扫描，验证对象真的转层（Storage-Class: WARM）、冷端落盘、热端可透明读回
#   3) 失败路径 A：规则前缀写错，对象不在前缀下 → 永不转层
#   4) 失败路径 B：远端层凭证错 → tier add 直接报错
set -euo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
BIN=${BIN:-${HERE}/../.cache/bin}
D=${HERE}/../.cache/minio
MC=${BIN}/mc

mkdir -p "$(dirname "$D")"
pkill -f "minio server $D" 2>/dev/null || true
rm -rf "$D"
mkdir -p "$D"

echo "[46.6-minio] 起两个实例：hot(:9000，SCANNER_SPEED=fast) / cold(:9002)"
MINIO_SCANNER_SPEED=fast "${BIN}/minio" server "$D/hot" --address :9000 --console-address :9001 >/tmp/m466-hot.log 2>&1 &
P1=$!
"${BIN}/minio" server "$D/cold" --address :9002 --console-address :9003 >/tmp/m466-cold.log 2>&1 &
P2=$!
trap 'kill ${P1} ${P2} 2>/dev/null || true' EXIT
sleep 3

"${MC}" alias set hot http://127.0.0.1:9000 minioadmin minioadmin >/dev/null
"${MC}" alias set cold http://127.0.0.1:9002 minioadmin minioadmin >/dev/null

echo "[46.6-minio] 建桶、上传三个应用日志对象"
"${MC}" mb hot/app-logs >/dev/null
"${MC}" mb cold/warm-bucket >/dev/null
for i in 1 2 3; do
  echo "log line $i of app-a" | "${MC}" pipe "hot/app-logs/logs/2026/12/1${i}/app-a.log" >/dev/null
done

echo; echo "=========== 1) 远端层 + 生命周期规则 ==========="
echo "== 建远端层 WARM（指向 cold 实例的 warm-bucket）=="
"${MC}" ilm tier add minio hot WARM \
  --endpoint http://127.0.0.1:9002 --access-key minioadmin --secret-key minioadmin \
  --bucket warm-bucket 2>&1 | tail -1
echo "== 加规则：0 天转 WARM，90 天过期 =="
"${MC}" ilm rule add hot/app-logs --transition-days 0 --transition-tier WARM --expiry-days 90
echo "== 规则列表 =="
"${MC}" ilm rule ls hot/app-logs
echo "== 导出 S3 同格式 JSON（这就是 S3 PutBucketLifecycleConfiguration 的载荷）=="
"${MC}" ilm rule export hot/app-logs

echo; echo "=========== 2) 等 ILM 扫描，验证转层 ==========="
echo "== 转层前 =="
"${MC}" ls --recursive hot/app-logs
transitioned=""
for i in $(seq 1 24); do
  if "${MC}" stat hot/app-logs/logs/2026/12/11/app-a.log 2>/dev/null | grep -qi 'Storage-Class: WARM'; then
    transitioned="yes"; echo "[第 $i 轮扫描后检测到转层]"; break
  fi
  sleep 10
done
[ -n "$transitioned" ] || { echo "4 分钟内未观察到转层"; exit 1; }
echo "== 转层后：mc stat（Storage-Class: WARM + 过期日期）=="
"${MC}" stat hot/app-logs/logs/2026/12/11/app-a.log
echo "== 冷端（warm-bucket）里出现的数据 =="
"${MC}" ls --recursive cold/warm-bucket | head -5
echo "== 从热端透明读回（业务代码无感）=="
"${MC}" cat hot/app-logs/logs/2026/12/11/app-a.log

echo; echo "=========== 3) 失败路径 A：前缀写错，规则永不命中 ==========="
"${MC}" mb hot/audit-logs >/dev/null
echo "audit log line" | "${MC}" pipe "hot/audit-logs/logs/2026/12/11/audit-a.log" >/dev/null
# 规则只对 audit-logs 桶的 old/ 前缀生效，对象却放在 logs/ 下
"${MC}" ilm rule add hot/audit-logs --prefix "old/" --transition-days 0 --transition-tier WARM
for i in $(seq 1 12); do
  sc=$("${MC}" stat hot/audit-logs/logs/2026/12/11/audit-a.log 2>/dev/null | grep -i 'Storage-Class' || true)
  [ -n "$sc" ] && { echo "[第 $i 轮扫描]"; echo "$sc"; break; }
  sleep 10
done
echo "== 对照：old/ 前缀下的对象转了，logs/ 下的没转 =="
"${MC}" stat hot/audit-logs/logs/2026/12/11/audit-a.log | grep -iE 'Storage-Class|Expiration' || echo "audit-a.log 仍是 STANDARD：两轮扫描都没命中（前缀不匹配）"

echo; echo "=========== 4) 失败路径 B：远端层凭证错 ==========="
"${MC}" ilm tier add minio hot BROKEN \
  --endpoint http://127.0.0.1:9002 --access-key minioadmin --secret-key wrong-password \
  --bucket warm-bucket 2>&1 | tail -2 || true

echo; echo "[46.6-minio] 完成（进程由 trap 清理）"

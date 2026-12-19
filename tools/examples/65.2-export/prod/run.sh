#!/bin/bash
# 65.2 生产版复现脚本：PostgreSQL 16.16 + Vault 1.19.0 (transit) + Go 1.27.1 静态二进制
# 在 Ubuntu 24.04.1 LTS / Docker 29.10.2 上跑通；脚本只操作 luban652-* 命名的资源。
# 用法：bash run.sh <build|up|init|export|kms|pitr|shred|gov|down|all>
set -euo pipefail
BASE=${BASE:-/root/luban652}
NET=luban652-net
PG=luban652-pg
VAULT=luban652-vault
RESTORE=luban652-pgrestore
WORK=$BASE/work
LOG=$BASE/logs
mkdir -p "$WORK" "$LOG" "$BASE/archive" "$BASE/backup" "$BASE/restore"
chmod 777 "$BASE/archive" "$BASE/backup" "$BASE/restore"
APP="docker run --rm --network $NET -v $BASE/prod:/app -v $WORK:/work -w /app -e ACTOR=${ACTOR:-ops-a} golang:1.27.1-bookworm /app/saasctl"
PSQL="docker exec $PG psql -U postgres -d saas -v ON_ERROR_STOP=1 -tA"

build() { # 在 golang:1.27.1-bookworm 里编译 Linux 静态二进制
  docker run --rm -v "$BASE/prod:/src" -w /src -e GOPROXY=https://goproxy.cn,https://proxy.golang.org,direct \
    golang:1.27.1-bookworm sh -c 'go mod tidy && gofmt -l . && go vet ./... && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o saasctl .'
}

up() {
  docker network inspect $NET >/dev/null 2>&1 || docker network create $NET
  docker run -d --name $PG --network $NET -e POSTGRES_PASSWORD=luban652 -e POSTGRES_DB=saas \
    -v luban652-pgdata:/var/lib/postgresql/data -v $BASE/archive:/archive -v $BASE/backup:/backup \
    postgres:16-alpine -c wal_level=replica -c archive_mode=on -c "archive_command=cp %p /archive/%f" -c archive_timeout=5 >/dev/null
  docker run -d --name $VAULT --network $NET -e VAULT_DEV_ROOT_TOKEN_ID=root \
    hashicorp/vault:1.19.0 server -dev -dev-root-token-id=root -dev-listen-address=0.0.0.0:8200 >/dev/null
  for i in $(seq 1 60); do docker exec $PG pg_isready -U postgres -q && break; sleep 1; done
  for i in $(seq 1 60); do
    docker exec -e VAULT_ADDR=http://127.0.0.1:8200 -e VAULT_TOKEN=root $VAULT vault secrets list >/dev/null 2>&1 && break
    sleep 1
  done
  docker exec -e VAULT_ADDR=http://127.0.0.1:8200 -e VAULT_TOKEN=root $VAULT vault secrets list | grep -q '^transit/' || \
    docker exec -e VAULT_ADDR=http://127.0.0.1:8200 -e VAULT_TOKEN=root $VAULT vault secrets enable transit >/dev/null
  docker exec $PG psql -U postgres -d saas -tAc "select version(); show archive_mode; show archive_command;"
}

init() { $APP init | tee "$LOG/init.txt"; $APP status | tee "$LOG/status.txt"; }

do_export() {
  rm -rf "$WORK/export-full" "$WORK/export-resume"
  {
    echo "== 全量导出 t-001 =="; $APP export --tenant t-001 --page 5000 --out /work/export-full
    echo "== 中断：写满 part2 后进程退出 =="; $APP export --tenant t-001 --page 5000 --out /work/export-resume --stop-after 2
    echo "== 从 manifest 续传 =="; $APP export --tenant t-001 --page 5000 --out /work/export-resume --resume
    echo "== 重投同一导出请求（已完成）=="; $APP export --tenant t-001 --page 5000 --out /work/export-resume --resume
  } | tee "$LOG/export.txt"
  python3 - <<'PY' | tee -a "$LOG/export.txt"
import json
a=json.load(open("/root/luban652/work/export-full/manifest.json"))
b=json.load(open("/root/luban652/work/export-resume/manifest.json"))
print("full parts:", [(p["part_no"],p["rows"],p["sha256"][:8]) for p in a["parts"]])
print("resume parts:", [(p["part_no"],p["rows"],p["sha256"][:8]) for p in b["parts"]])
print("part3 sha equal:", a["parts"][2]["sha256"]==b["parts"][2]["sha256"], "total rows equal:", a["total_rows"]==b["total_rows"]==12347)
PY
}

kms() {
  {
    echo "== 正常读取 t-001 id=1 =="; $APP read --tenant t-001 --id 1
    echo "== docker pause $VAULT =="; docker pause $VAULT
    echo "== KMS 不可用时读取 t-001 id=1 =="; s=$(date +%s%N); $APP read --tenant t-001 --id 1 || rc=$?; e=$(date +%s%N)
    echo "exit=${rc:-0} elapsed_ms=$(( (e-s)/1000000 ))"
    echo "== docker unpause $VAULT =="; docker unpause $VAULT
    echo "== 恢复后读取 t-001 id=1 =="; $APP read --tenant t-001 --id 1
  } 2>&1 | tee "$LOG/kms-pause.txt"
}

pitr() {
  {
    echo "== 重置演示数据 =="
    $PSQL -c "DELETE FROM records WHERE tenant_id='t-001' AND id>=20001;"
    rm -f "$BASE"/archive/*
    echo "== 0. 基线 =="
    $PSQL -c "SELECT 't-001='||count(*) FROM records WHERE tenant_id='t-001'; SELECT 't-002='||count(*) FROM records WHERE tenant_id='t-002';"
    echo "== 1. pg_basebackup =="
    rm -rf "$BASE/backup/base"; mkdir -p "$BASE/backup/base"; chmod 777 "$BASE/backup/base"
    docker exec $PG pg_basebackup -U postgres -D /backup/base -Ft -z -X stream -c fast
    ls -lh "$BASE/backup/base"
    echo "== 2. t-001 新增 5 行，切 WAL，记 T1 =="
    $PSQL -c "INSERT INTO records(tenant_id,id,email,amount,payload) SELECT 't-001',20000+g,email,amount,'pitr-'||g FROM records, generate_series(1,5) g WHERE records.tenant_id='t-001' AND records.id=1;"
    $PSQL -c "SELECT pg_switch_wal();"; sleep 2
    T1=$($PSQL -c "SELECT to_char(clock_timestamp() at time zone 'UTC','YYYY-MM-DD HH24:MI:SS.US')||'+00'"); echo "T1=$T1"; sleep 1
    echo "== 3. 误操作：DELETE t-002 =="
    $PSQL -c "DELETE FROM records WHERE tenant_id='t-002';"
    $PSQL -c "SELECT 't-002_after_mistake='||count(*) FROM records WHERE tenant_id='t-002'; SELECT pg_switch_wal();"; sleep 2
    echo "== 4. 误删后 t-001 又写入 2 行（T1 之后） =="
    $PSQL -c "INSERT INTO records(tenant_id,id,email,amount,payload) SELECT 't-001',20005+g,email,amount,'pitr-'||(5+g) FROM records, generate_series(1,2) g WHERE records.tenant_id='t-001' AND records.id=1;"
    $PSQL -c "SELECT pg_switch_wal();"; sleep 2
    echo "== 5. 临时实例恢复到 T1 =="
    docker rm -f $RESTORE >/dev/null 2>&1 || true
    rm -rf "$BASE"/restore/*; chmod 777 "$BASE/restore"
    tar xzf "$BASE/backup/base/base.tar.gz" -C "$BASE/restore"
    mkdir -p "$BASE/restore/pg_wal"; tar xzf "$BASE/backup/base/pg_wal.tar.gz" -C "$BASE/restore/pg_wal"
    cat >> "$BASE/restore/postgresql.conf" <<CONF
restore_command = 'cp /archive/%f %p'
recovery_target_time = '$T1'
recovery_target_action = 'promote'
CONF
    touch "$BASE/restore/recovery.signal"
    docker run --rm -v "$BASE/restore:/restore" --entrypoint chown postgres:16-alpine -R 70:70 /restore
    start_ms=$(date +%s%3N)
    docker run -d --name $RESTORE --network $NET -v "$BASE/restore:/var/lib/postgresql/data" -v "$BASE/archive:/archive" -v "$BASE/backup:/backup" \
      -e POSTGRES_PASSWORD=luban652 -e POSTGRES_DB=saas postgres:16-alpine -c archive_mode=off >/dev/null
    for i in $(seq 1 120); do
      v=$(docker exec $RESTORE psql -U postgres -d saas -tAc "SELECT pg_is_in_recovery()" 2>/dev/null || echo t)
      [ "$v" = "f" ] && break; sleep 0.5
    done
    ready_ms=$(date +%s%3N); echo "恢复耗时(起容器 → 可读写)= $((ready_ms-start_ms)) ms"
    echo "== 6. 临时实例（T1）查询 =="
    docker exec $RESTORE psql -U postgres -d saas -tA -c "SELECT 'temp_t-002='||count(*) FROM records WHERE tenant_id='t-002'; SELECT 'temp_t-001='||count(*) FROM records WHERE tenant_id='t-001'; SELECT 'temp_t-001_after_T1='||count(*) FROM records WHERE tenant_id='t-001' AND id IN (20006,20007);"
    echo "== 7. 只把 t-002 抽出导回生产库 =="
    x1=$(date +%s%3N)
    docker exec $RESTORE psql -U postgres -d saas -v ON_ERROR_STOP=1 -c "\copy (SELECT tenant_id,id,email,amount,payload,created_at FROM records WHERE tenant_id='t-002' ORDER BY id) TO '/backup/t002-copy.txt'"
    docker exec $PG psql -U postgres -d saas -v ON_ERROR_STOP=1 -c "\copy records(tenant_id,id,email,amount,payload,created_at) FROM '/backup/t002-copy.txt'"
    x2=$(date +%s%3N); echo "抽取+导回耗时= $((x2-x1)) ms"
    echo "== 8. 生产库状态 =="
    $PSQL -c "SELECT 'prod_t-002='||count(*) FROM records WHERE tenant_id='t-002'; SELECT 'prod_t-001='||count(*) FROM records WHERE tenant_id='t-001'; SELECT 'prod_t-001_after_T1='||count(*) FROM records WHERE tenant_id='t-001' AND id IN (20006,20007);"
    $APP read --tenant t-002 --id 1
    docker rm -f $RESTORE >/dev/null; rm -rf "$BASE"/restore/* "$BASE/backup/t002-copy.txt"
  } 2>&1 | tee "$LOG/pitr.txt"
}

shred() {
  {
    echo "== 1. dry-run 删除计划 =="; $APP shred-plan --tenant t-002
    echo "== 2. 申请删除（冷静期 60s） =="
    OUT1=$($APP shred-request --tenant t-002 --grace 60s --approved-by ops-b --ticket T-2026-0042); echo "$OUT1"
    TASK1=$(echo "$OUT1" | sed -n 's/.*task=\(del-[^ ]*\).*/\1/p')
    $APP read --tenant t-002 --id 1 || true
    echo "== 3. 冷静期内取消 =="; $APP shred-cancel --task $TASK1; $APP read --tenant t-002 --id 1
    echo "== 4. 重新申请删除 =="
    OUT2=$($APP shred-request --tenant t-002 --grace 60s --approved-by ops-b --ticket T-2026-0043); echo "$OUT2"
    TASK2=$(echo "$OUT2" | sed -n 's/.*task=\(del-[^ ]*\).*/\1/p')
    echo "== 5. L1-L3 删除 =="; $APP delete-execute --task $TASK2
    echo "== 6. 删除后状态 =="; $APP status
    echo "== 7. 备份副本仍可解密 =="; $APP read --backup --tenant t-002 --id 1
    echo "== 8. 删除后取消：被拒 =="; $APP shred-cancel --task $TASK2 || true
    echo "== 9. 冷静期未到 finalize：被拒 =="; $APP shred-finalize --task $TASK2 --approved-by ops-b || true
    echo "== 10. 等冷静期到点 =="
    for i in $(seq 1 90); do
      ok=$(docker exec $PG psql -U postgres -d saas -tAc "SELECT scheduled_at <= now() FROM delete_task WHERE task_id='$TASK2'")
      [ "$ok" = "t" ] && break; sleep 1
    done
    echo "等待了 ${i}s"; $APP shred-finalize --task $TASK2 --approved-by ops-b
    echo "== 11. 销毁后状态 =="; $APP status
    echo "== 12. 读 t-002：拒绝 =="; $APP read --tenant t-002 --id 1 || true
    echo "== 13. 备份副本解不开 =="; $APP read --backup --tenant t-002 --id 1
    echo "== 14. Vault 剩余密钥 =="; docker exec -e VAULT_ADDR=http://127.0.0.1:8200 -e VAULT_TOKEN=root $VAULT vault list transit/keys
    echo "== 15. t-001 不受影响 =="; $APP read --tenant t-001 --id 1
  } 2>&1 | tee "$LOG/shred.txt"
}

gov() {
  {
    echo "== 1. 数据驻留路由 =="; $APP route --tenant t-001; $APP route --tenant t-002
    echo "== 2. 无映射：fail-closed =="; $APP route --tenant t-404 || true
    echo "== 3. 跨租户无工单：拒绝 =="
    docker run --rm --network $NET -v "$BASE/prod:/app" -w /app -e ACTOR=cs-agent golang:1.27.1-bookworm /app/saasctl cross-read --tenant t-001 --id 1 || true
    echo "== 4. 跨租户带工单：放行 =="
    docker run --rm --network $NET -v "$BASE/prod:/app" -w /app -e ACTOR=cs-agent golang:1.27.1-bookworm /app/saasctl cross-read --tenant t-001 --id 1 --ticket T-2026-0099
    echo "== 5. 按租户审计 =="; $APP audit --tenant t-002
  } 2>&1 | tee "$LOG/governance.txt"
}

down() {
  docker rm -f $PG $VAULT $RESTORE >/dev/null 2>&1 || true
  docker network rm $NET >/dev/null 2>&1 || true
  docker volume rm luban652-pgdata >/dev/null 2>&1 || true
}

case "${1:-all}" in
  build) build ;;
  up) up ;;
  init) init ;;
  export) do_export ;;
  kms) kms ;;
  pitr) pitr ;;
  shred) shred ;;
  gov) gov ;;
  down) down ;;
  all) build; up; init; do_export; kms; pitr; shred; gov; down ;;
  *) echo "usage: bash run.sh <build|up|init|export|kms|pitr|shred|gov|down|all>"; exit 2 ;;
esac

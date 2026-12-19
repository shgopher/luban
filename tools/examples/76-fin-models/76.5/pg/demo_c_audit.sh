#!/usr/bin/env bash
# demo_c_audit.sh：只追加审计表、权限/触发器拦截、哈希链断链、锚点检出、恢复
set -uo pipefail
export PAGER=cat
cd "$(dirname "$0")"
NEW=luban765-pg2
R="docker exec -u postgres $NEW psql -U postgres -d auditdb"
APP="docker exec -e PGPASSWORD=app_pw -u postgres $NEW psql -h 127.0.0.1 -U app_role -d auditdb"

echo "### C1 应用账号追加 5 条审计记录（双时间戳 + 自动接链）"
$APP -v ON_ERROR_STOP=1 -c "INSERT INTO audit_log(occurred_at,actor,action,detail) VALUES
('2026-12-18 22:15:01+08','ops-li','开户','客户 C9001 开立 I 类户，证件已核验'),
('2026-12-18 22:18:30+08','ops-li','限额变更','C9001 单笔限额 50000→20000，附审批单 SP-771'),
('2026-12-18 22:21:12+08','ops-wang','手工调账','内部户 2002 转入 1000 元，双人复核：ops-zhao'),
('2026-12-18 22:25:40+08','ops-zhao','复核','同意调账凭证 CZ-012，核对原始流水 P03'),
('2026-12-18 22:31:05+08','ops-li','导出','导出 T 日流水 1200 条，用途：监管报送');"
$R -c "SELECT seq, actor, action, left(prev_hash,16) AS prev16, left(hash,16) AS hash16 FROM audit_log ORDER BY seq;"

echo "### C2 校验：整链有效"
docker exec -i -u postgres $NEW psql -U postgres -d auditdb < verify_chain.sql

echo "### C3 失败路径1：应用账号改/删审计记录"
$APP -c "UPDATE audit_log SET detail='内部户 2002 转入 10000 元' WHERE seq=3;" 2>&1
$APP -c "DELETE FROM audit_log WHERE seq=3;" 2>&1

echo "### C4 失败路径2：DBA 直接用超级用户改（触发器拦截）"
$R -c "UPDATE audit_log SET detail='内部户 2002 转入 10000 元' WHERE seq=3;" 2>&1
$R -c "DELETE FROM audit_log WHERE seq=3;" 2>&1

echo "### C5 恶意 DBA：先禁用触发器，再改第 3 条（只改内容不改哈希）"
ANCHOR=$($R -tAc "SELECT hash FROM audit_log ORDER BY seq DESC LIMIT 1;")
echo "篡改前链尾摘要(锚点) = $ANCHOR"
$R -c "ALTER TABLE audit_log DISABLE TRIGGER trg_audit_append_only;"
$R -c "UPDATE audit_log SET detail='内部户 2002 转入 10000 元，双人复核：ops-zhao' WHERE seq=3;"
docker exec -i -u postgres $NEW psql -U postgres -d auditdb < verify_chain.sql

echo "### C6 恶意 DBA 接着重算第 3 条哈希（想让本条也通过）"
$R -c "UPDATE audit_log SET hash = encode(sha256(convert_to(prev_hash || '|' || actor || '|' || action || '|' || detail, 'UTF8')), 'hex') WHERE seq=3;"
docker exec -i -u postgres $NEW psql -U postgres -d auditdb < verify_chain.sql

echo "### C7 恶意 DBA 重算第 3..5 条整条链（内部校验全绿），但链尾锚点变了"
$R -c "DO \$\$ DECLARE r record; v_prev char(64); v_hash char(64); BEGIN SELECT hash INTO v_prev FROM audit_log WHERE seq=2; FOR r IN SELECT * FROM audit_log WHERE seq>=3 ORDER BY seq LOOP v_hash := encode(sha256(convert_to(v_prev || '|' || r.actor || '|' || r.action || '|' || r.detail,'UTF8')),'hex'); UPDATE audit_log SET prev_hash=v_prev, hash=v_hash WHERE seq=r.seq; v_prev := v_hash; END LOOP; END \$\$;"
docker exec -i -u postgres $NEW psql -U postgres -d auditdb < verify_chain.sql
NEWANCHOR=$($R -tAc "SELECT hash FROM audit_log ORDER BY seq DESC LIMIT 1;")
echo "现在链尾摘要 = $NEWANCHOR"
if [ "$ANCHOR" = "$NEWANCHOR" ]; then echo "锚点比对：一致"; else echo "锚点比对：不一致 → 整链被重算，外部锚点检出篡改"; fi

echo "### C8 恢复触发器 + 备份（可退的两件事）"
$R -c "ALTER TABLE audit_log ENABLE TRIGGER trg_audit_append_only;"
$R -c "UPDATE audit_log SET detail='x' WHERE seq=3;" 2>&1
docker exec -u postgres $NEW pg_dump -U postgres -d auditdb -t audit_log > /root/luban765/audit_backup.sql
echo "pg_dump 行数: $(wc -l < /root/luban765/audit_backup.sql)"
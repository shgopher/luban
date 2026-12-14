#!/bin/sh
# 远程验证：只新建临时目录，不删除任何远程对象；用既有 SSH 公钥，不用密码。
set -e
D=$(cd "$(dirname "$0")" && pwd)
RDIR=$(ssh -o BatchMode=yes -o ConnectTimeout=10 root@189.24.91.75 'mktemp -d /root/luban266-XXXXXX')
printf 'remote dir: %s\n' "$RDIR"
ssh -o BatchMode=yes root@189.24.91.75 "mkdir -p '$RDIR/principle' '$RDIR/production' '$RDIR/fixtures' '$RDIR/raw'"
scp -q "$D/principle/go.mod" "$D/principle/main.go" "$D/principle/deps.tsv" "root@189.24.91.75:$RDIR/principle/"
scp -q "$D/production/go.mod" "$D/production/main.go" "root@189.24.91.75:$RDIR/production/"
scp -q "$D/rules.json" "$D/baseline.json" "$D/remote-commands.sh" "root@189.24.91.75:$RDIR/"
scp -q -r "$D/fixtures/." "root@189.24.91.75:$RDIR/fixtures/"
ssh -o BatchMode=yes root@189.24.91.75 "sh '$RDIR/remote-commands.sh' '$RDIR'" > "$D/raw/production-remote-raw.txt" 2>&1
printf 'remote raw: %s/raw/production-remote-raw.txt\n' "$D"

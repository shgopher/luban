#!/bin/sh
# 可退演示：默认 warn 只打印；改成 block 后拒绝超阈值推送；改回 warn 或移走钩子即恢复。
set -eu
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN=/tmp/luban588-archjudge
RUN=/tmp/run
DEV="$RUN/dev"
BARE="$RUN/core-order.git"
[ -x "$BIN" ] || (cd "$ROOT" && go build -o "$BIN" ./production)
[ -d "$DEV" ] || sh "$ROOT/production/seed-repo.sh" "$RUN"

cp "$ROOT/production/hook/pre-receive" "$BARE/hooks/pre-receive"
chmod +x "$BARE/hooks/pre-receive"
cat > "$BARE/hooks/archjudge.env" <<EOF
ARCHJUDGE_BIN=$BIN
ARCHJUDGE_MODE=warn
ARCHJUDGE_THRESHOLD=2.0
EOF
echo "钩子配置："
cat "$BARE/hooks/archjudge.env"
echo

echo "== 可退一：默认 warn，超阈值也只打印，不拦推送 =="
git -C "$DEV" fetch -q origin main
git -C "$DEV" checkout -q -B push-warn origin/main
awk '{ if ($0 == "\treturn sum" && !done) {
        print "\tvar points int64";
        print "\tfor _, it := range o.Items {";
        print "\t\tpoints += int64(it.Qty) * 10";
        print "\t}";
        print "\tsum -= points";
        print "\tif sum < 0 {";
        print "\t\tsum = 0";
        print "\t}";
        done = 1;
      } print }' "$DEV/core/order.go" > "$DEV/core/order.go.tmp"
mv "$DEV/core/order.go.tmp" "$DEV/core/order.go"
git -C "$DEV" commit -q -am "feat: 积分抵扣"
git -C "$DEV" push origin HEAD:main 2>&1
echo "push 退出码=$?"
echo

echo "== 切成 block 模式后，下一个同样大小的提交被拒绝 =="
sed -i 's/^ARCHJUDGE_MODE=.*/ARCHJUDGE_MODE=block/' "$BARE/hooks/archjudge.env"
git -C "$DEV" fetch -q origin main
git -C "$DEV" checkout -q -B push-block origin/main
awk '{ if ($0 == "\treturn sum" && !done) {
        print "\tvar gift int64";
        print "\tfor _, it := range o.Items {";
        print "\t\tgift += int64(it.Qty) * 5";
        print "\t}";
        print "\tsum -= gift";
        print "\tif sum < 0 {";
        print "\t\tsum = 0";
        print "\t}";
        done = 1;
      } print }' "$DEV/core/order.go" > "$DEV/core/order.go.tmp"
mv "$DEV/core/order.go.tmp" "$DEV/core/order.go"
git -C "$DEV" commit -q -am "feat: 礼金券"
set +e
git -C "$DEV" push origin HEAD:main 2>&1
rc=$?
set -e
echo "push 退出码=$rc"
echo

echo "== 可退二：改回 warn，同一提交重新推送成功 =="
sed -i 's/^ARCHJUDGE_MODE=.*/ARCHJUDGE_MODE=warn/' "$BARE/hooks/archjudge.env"
git -C "$DEV" push origin HEAD:main 2>&1
echo "push 退出码=$?"
echo

echo "== 可退三：把钩子改名即彻底停用 =="
mv "$BARE/hooks/pre-receive" "$BARE/hooks/pre-receive.off"
git -C "$DEV" commit -q --allow-empty -m "chore: 钩子已停用"
git -C "$DEV" push origin HEAD:main 2>&1
echo "push 退出码=$?"
ls "$BARE/hooks" | grep pre-receive
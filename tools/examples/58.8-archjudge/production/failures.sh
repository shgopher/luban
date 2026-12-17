#!/bin/sh
# 三条真实会遇到的失败路径：混提交 / 纯注释提交 / 把逻辑挪出 core 绕过过滤。
set -eu
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN=/tmp/luban588-archjudge
RUN=/tmp/run
DEV="$RUN/dev"
[ -x "$BIN" ] || (cd "$ROOT" && go build -o "$BIN" ./production)
[ -d "$DEV" ] || sh "$ROOT/production/seed-repo.sh" "$RUN"
git -C "$DEV" checkout -q main
git -C "$DEV" reset -q --hard main

echo "== 失败路径一：同一个提交混了两个相邻功能 =="
git -C "$DEV" checkout -q -B mix2 main
awk '{ if ($0 == "\treturn sum" && !done) { print "\tsum -= sum / 200"; print "\tsum -= 200"; done=1 } print }' \
  "$DEV/core/order.go" > "$DEV/core/order.go.tmp"
mv "$DEV/core/order.go.tmp" "$DEV/core/order.go"
git -C "$DEV" commit -q -am "feat: 随机立减和满减放在一个提交"
"$BIN" -repo "$DEV" -old HEAD^ -new HEAD -path core

git -C "$DEV" checkout -q -B split2 main
awk '{ if ($0 == "\treturn sum" && !done) { print "\tsum -= sum / 200"; done=1 } print }' \
  "$DEV/core/order.go" > "$DEV/core/order.go.tmp"
mv "$DEV/core/order.go.tmp" "$DEV/core/order.go"
git -C "$DEV" commit -q -am "feat: 随机立减"
"$BIN" -repo "$DEV" -old HEAD^ -new HEAD -path core
awk '{ if ($0 == "\treturn sum" && !done) { print "\tsum -= 200"; done=1 } print }' \
  "$DEV/core/order.go" > "$DEV/core/order.go.tmp"
mv "$DEV/core/order.go.tmp" "$DEV/core/order.go"
git -C "$DEV" commit -q -am "feat: 满减"
"$BIN" -repo "$DEV" -old HEAD^ -new HEAD -path core
echo

echo "== 失败路径二：纯注释提交也计分 =="
git -C "$DEV" checkout -q -B fmt main
awk '{ if (!done && $0 == "func Validate(o Order) error {") {
        print;
        for (i = 1; i <= 6; i++) print "\t// 校验说明 " i;
        done = 1;
      } else print }' "$DEV/core/order.go" > "$DEV/core/order.go.tmp"
mv "$DEV/core/order.go.tmp" "$DEV/core/order.go"
git -C "$DEV" commit -q -am "docs: 只补了 6 行注释"
echo "改动行数：$(git -C "$DEV" show --numstat --format= HEAD -- core | tr '\t' ' ')"
"$BIN" -repo "$DEV" -old HEAD^ -new HEAD -path core
echo

echo "== 失败路径三：把逻辑挪到 peripheral/ 绕过 core 路径过滤 =="
git -C "$DEV" checkout -q -B bypass main
mkdir -p "$DEV/peripheral"
cat > "$DEV/peripheral/coupon.go" <<'EOF'
package peripheral

// Apply 计算优惠券抵扣：满 100 减 10，最多减 50。
func Apply(sum int64) int64 {
	if sum < 10000 {
		return sum
	}
	off := sum / 10
	if off > 5000 {
		off = 5000
	}
	return sum - off
}
EOF
awk '{ if ($0 == "\treturn sum" && !done) { print "\tsum = peripheral.Apply(sum)"; done=1 } print }' \
  "$DEV/core/order.go" > "$DEV/core/order.go.tmp"
mv "$DEV/core/order.go.tmp" "$DEV/core/order.go"
git -C "$DEV" add peripheral/coupon.go core/order.go
git -C "$DEV" commit -q -m "feat: 优惠券逻辑挪到周边"
echo "本次提交的改动统计："
git -C "$DEV" show --stat --format= HEAD
"$BIN" -repo "$DEV" -old HEAD^ -new HEAD -path core
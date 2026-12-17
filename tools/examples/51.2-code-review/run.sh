#!/bin/sh
# 评审门禁可复跑脚本：建临时 git 仓库 → 编译 → 跑原理版与生产版 → 打印退出码。
set -e
ROOT=$(cd "$(dirname "$0")" && pwd)
WORK=${1:-/tmp/luban512-review}
mkdir -p "$WORK"
cd "$WORK"

# 造一个两轮评审的仓库：main 作为基线，feat 分支带两次提交
mkrepo() {
  d=$1
  mkdir -p "$d"
  cd "$d"
  git init -q -b main
  git config user.email review@example.com
  git config user.name Reviewer
  printf 'package order\n\nfunc Total() int { return 0 }\n' > order.go
  git add . && git commit -q -m 'feat(order): 实现 Total'
  git checkout -q -b feat
  printf 'package order\n\nfunc Total() int {\n\tsum := 0\n\treturn sum\n}\n' > order.go
  git add . && git commit -q -m 'feat(order): 补全实现'
  cd "$WORK"
}

# 场景 1：干净的小 PR
mkrepo "$WORK/ok"
cat > "$WORK/ok/review-state.json" <<'EOF'
{"owners":["@org/backend"],"approved":["@org/backend"],"ci":"success"}
EOF

# 场景 2：超大 PR（> 400 行）
mkrepo "$WORK/big"
i=0
while [ "$i" -lt 420 ]; do
  printf '// padding line %s\n' "$i" >> "$WORK/big/order.go"
  i=$((i + 1))
done
cd "$WORK/big" && git add . && git commit -q -m 'chore: padding' && cd "$WORK"
cp "$WORK/ok/review-state.json" "$WORK/big/review-state.json"

# 场景 3：历史里留 fixup!
mkrepo "$WORK/fixup"
cd "$WORK/fixup" && git commit -q --allow-empty -m 'fixup! feat(order): 补全实现' && cd "$WORK"
cp "$WORK/ok/review-state.json" "$WORK/fixup/review-state.json"

# 场景 4：缺属主批准
mkrepo "$WORK/noowner"
cat > "$WORK/noowner/review-state.json" <<'EOF'
{"owners":["@org/backend"],"approved":["@org/random"],"ci":"success"}
EOF

# 场景 5：CI 未绿
mkrepo "$WORK/cired"
cat > "$WORK/cired/review-state.json" <<'EOF'
{"owners":["@org/backend"],"approved":["@org/backend"],"ci":"failure"}
EOF

# 场景 6：缺状态文件（CI 没生成审批证据）
mkrepo "$WORK/nostate"

go build -o "$WORK/principle-bin" "$ROOT/principle/main.go"
go build -o "$WORK/gate" "$ROOT/production/main.go"

echo '=== 原理版：M/M/1 排队账 ==='
"$WORK/principle-bin"
echo
echo '=== 生产版：评审门禁六个场景 ==='
for s in ok big fixup noowner cired nostate; do
  echo "--- $s ---"
  set +e
  "$WORK/gate" "$WORK/$s" main 400
  rc=$?
  set -e
  echo "exit=$rc"
done

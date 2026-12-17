#!/bin/sh
# 两轮评审的真实 git 回显：第二轮只看增量 + fixup 折叠的两种 rebase 写法。
set -e
WORK=${1:-/tmp/luban512-gitflow}
mkdir -p "$WORK"
cd "$WORK"
git init -q -b main
git config user.email review@example.com
git config user.name Reviewer
printf '# order service\n' > README.md
git add . && git commit -q -m 'chore: 初始化仓库'

git checkout -q -b feat
printf 'package order\n\ntype Item struct { Price, Qty int }\n\nfunc Total(items []Item) int { return 0 }\n' > order.go
git add . && git commit -q -m 'feat(order): 实现 Total'
FIRST=$(git rev-parse HEAD)
printf 'package order\n\nimport "testing"\n\nfunc TestTotal(t *testing.T) {\n\tif Total([]Item{{2, 3}}) != 6 { t.Fatal("want 6") }\n}\n' > order_test.go
git add . && git commit -q -m 'test(order): 覆盖 Total 基础用例'
OLD=$(git rev-parse HEAD)

printf 'package order\n\ntype Item struct { Price, Qty int }\n\nfunc Total(items []Item) int {\n\tif items == nil { return 0 }\n\tsum := 0\n\tfor _, it := range items { sum += it.Price * it.Qty }\n\treturn sum\n}\n' > order.go
git commit -q -a --fixup="$FIRST"
printf 'package order\n\nimport "testing"\n\nfunc TestTotal(t *testing.T) {\n\tif Total([]Item{{2, 3}}) != 6 { t.Fatal("want 6") }\n\tif Total(nil) != 0 { t.Fatal("want 0") }\n}\n' > order_test.go
git commit -q -a -m 'test(order): 补空输入用例'

echo '=== 折叠前：历史里留着 fixup ==='
git log --oneline
echo
echo '=== 错误写法：从上一轮 tip rebase（目标提交不在范围内） ==='
git checkout -q -b wrong
GIT_SEQUENCE_EDITOR=true git rebase -i --autosquash "$OLD" >/dev/null 2>&1 || true
git log --oneline | head -5
echo
echo '=== 正确写法：从上游 main rebase（目标提交进入范围） ==='
git checkout -q feat
GIT_SEQUENCE_EDITOR=true git rebase -i --autosquash main >/dev/null 2>&1
git log --oneline
echo
echo '=== 第二轮只看增量：git range-diff main..$OLD main..HEAD ==='
git range-diff main.."$OLD" main..HEAD

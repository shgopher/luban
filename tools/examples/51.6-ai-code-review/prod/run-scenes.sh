#!/bin/bash
# 可复跑场景：造一个固定 commit 的真实 git 仓库，跑门禁的六条退出路径。
# 用法：bash run-scenes.sh <WORK_DIR>
# 幂等：WORK_DIR 里已有 main.go 就跳过 setup，docker 挂载同一目录可直接复用。
set -u
WORK="$1"
BASE="$(cd "$(dirname "$0")" && pwd)"

git config --global --add safe.directory '*' >/dev/null 2>&1

if [ ! -f "$WORK/main.go" ]; then
  mkdir -p "$WORK/fixtures"
  cp "$BASE/main.go" "$WORK/main.go"
  cp "$BASE/findings.json" "$WORK/fixtures/escalate.json"

  # 固定 commit 元数据：三端造出的仓库 commit hash 完全一致。
  export GIT_AUTHOR_NAME=reviewer GIT_AUTHOR_EMAIL=r@example.com
  export GIT_COMMITTER_NAME=reviewer GIT_COMMITTER_EMAIL=r@example.com
  export GIT_AUTHOR_DATE="2026-01-02T03:04:05+00:00"
  export GIT_COMMITTER_DATE="2026-01-02T03:04:05+00:00"

  mkdir -p "$WORK/template"
  cd "$WORK/template"
  git init -q
  printf 'module example.com/review516\n\ngo 1.21\n' > go.mod
  cat > handler.go <<'EOF'
package main

import "fmt"

type Handler struct {
	Name string
}

func (h *Handler) Serve(id string) string {
	if id == "" {
		return "empty"
	}
	out := fmt.Sprintf("%s:%s", h.Name, id)
	return out
}
EOF
  cat > db.go <<'EOF'
package main

func Open() string {
	return "conn"
}
EOF
  cat > util.go <<'EOF'
package main

func Trim(s string) string {
	return s
}
EOF
  cat > handler_test.go <<'EOF'
package main

import "testing"

func TestServe(t *testing.T) {
	h := Handler{Name: "x"}
	if h.Serve("1") != "x:1" {
		t.Fatal("bad")
	}
}
EOF
  git add -A
  git commit -qm "base: add handler, db, util"

  export GIT_AUTHOR_DATE="2026-01-03T03:04:05+00:00"
  export GIT_COMMITTER_DATE="2026-01-03T03:04:05+00:00"
  sed -i.bak 's/return "empty"/return "EMPTY"/' handler.go
  rm -f handler.go.bak
  git add -A
  git commit -qm "fix: normalize empty reply"

  cat > "$WORK/fixtures/ok.json" <<'EOF'
[
  {"id":"F2","severity":"medium","confidence":"low","scope":"blocker","file":"handler.go","line":99,"kind":"行不存在→未验证"},
  {"id":"F3","severity":"high","confidence":"high","scope":"followup","file":"util.go","line":3,"kind":"文件不在本次 diff"}
]
EOF
  cat > "$WORK/fixtures/blocker.json" <<'EOF'
[
  {"id":"F1","severity":"high","confidence":"high","scope":"blocker","file":"handler.go","line":12,"kind":"已实测 blocker"}
]
EOF
  cat > "$WORK/fixtures/noloc.json" <<'EOF'
[
  {"id":"F9","severity":"critical","confidence":"high","scope":"blocker","file":"","line":0,"kind":"无 file:line 落点"}
]
EOF
  cd "$WORK"
fi

cd "$WORK"
GO111MODULE=off CGO_ENABLED=0 go build -o gate main.go

echo "HEAD=$(cd "$WORK/template" && git rev-parse --short HEAD)"
echo "DIFF=$(cd "$WORK/template" && git diff --name-only HEAD~1 HEAD | tr '\n' ',')"

fresh() { rm -rf "$WORK/s-$1"; cp -r "$WORK/template" "$WORK/s-$1"; }

echo "===== 场景1 ok：无 blocker/越界，可合 ====="
fresh ok
"$WORK/gate" -repo "$WORK/s-ok" -findings "$WORK/fixtures/ok.json"
echo "EXIT=$?"

echo "===== 场景2 blocker：已实测 blocker 打回 ====="
fresh blocker
"$WORK/gate" -repo "$WORK/s-blocker" -findings "$WORK/fixtures/blocker.json"
echo "EXIT=$?"

echo "===== 场景3 escalate：越界需改公共 API，停上报 ====="
fresh escalate
"$WORK/gate" -repo "$WORK/s-escalate" -findings "$WORK/fixtures/escalate.json"
echo "EXIT=$?"

echo "===== 场景4 noloc：finding 无 file:line，降级为建议 ====="
fresh noloc
"$WORK/gate" -repo "$WORK/s-noloc" -findings "$WORK/fixtures/noloc.json"
echo "EXIT=$?"

echo "===== 场景5 bad-format：gofmt 门禁拦下格式问题 ====="
fresh badformat
# 语义不变（Handler/Serve 仍在、测试仍过），只把格式写乱，让 gofmt -l 报文件名。
cat > "$WORK/s-badformat/handler.go" <<'EOF'
package main
import "fmt"
type Handler struct{
Name string
}
func (h *Handler) Serve(id string)string{
if id==""{return "EMPTY"}
out:=fmt.Sprintf("%s:%s",h.Name,id)
return out
}
EOF
"$WORK/gate" -repo "$WORK/s-badformat" -findings "$WORK/fixtures/ok.json"
echo "EXIT=$?"

echo "===== 场景6 bad-test：测试门禁拦下失败用例 ====="
fresh badtest
cat > "$WORK/s-badtest/handler_test.go" <<'EOF'
package main

import "testing"

func TestServe(t *testing.T) {
	h := Handler{Name: "x"}
	if h.Serve("1") != "WRONG" {
		t.Fatalf("got=%q want WRONG", h.Serve("1"))
	}
}
EOF
"$WORK/gate" -repo "$WORK/s-badtest" -findings "$WORK/fixtures/ok.json"
echo "EXIT=$?"

echo "===== 场景7 apply→rollback：写报告再回滚 ====="
fresh apply
"$WORK/gate" -repo "$WORK/s-apply" -findings "$WORK/fixtures/ok.json" -apply
echo "EXIT=$?"
echo "REVIEW_FILE:"
cat "$WORK/s-apply/REVIEW.md"
"$WORK/gate" -repo "$WORK/s-apply" -rollback
echo "EXIT=$?"

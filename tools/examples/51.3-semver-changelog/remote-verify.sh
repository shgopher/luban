#!/bin/sh
# 在远程 Ubuntu 的 /root/luban513-20261216/ 下运行；只写本目录与 --rm 容器。
set -u
cd /root/luban513-20261216 || exit 1
mkdir -p raw production
R=raw

{
  echo "### ENV"
  uname -a
  . /etc/os-release && echo "OS=$PRETTY_NAME"
  go version
  docker version --format 'DOCKER={{.Server.Version}}'
  git --version
  echo
  echo "### SOURCE SHA256"
  sha256sum principle/main.go production/main.go
} > "$R/00-env.txt" 2>&1

{
  echo "### NATIVE VET"
  GO111MODULE=off go vet ./principle ./production && echo VET_OK
  echo "### NATIVE PRINCIPLE"
  GO111MODULE=off go run principle/main.go
  echo "EXIT=$?"
} > "$R/01-native-principle.txt" 2>&1

GO111MODULE=off go build -o /tmp/luban513-gate-native production/main.go || exit 1
cd production || exit 1
{
  echo "### NATIVE GATE: good (dry-run)"; /tmp/luban513-gate-native; echo "EXIT=$?"
  echo "### NATIVE GATE: bad commit"; /tmp/luban513-gate-native -commits fixtures/bad-commit.tsv; echo "EXIT=$?"
  echo "### NATIVE GATE: breaking without migration"; /tmp/luban513-gate-native -commits fixtures/no-migration.tsv; echo "EXIT=$?"
  echo "### NATIVE GATE: trust git sort"; /tmp/luban513-gate-native -trust-git-sort; echo "EXIT=$?"
  echo "### NATIVE GATE: expect mismatch"; /tmp/luban513-gate-native -expect v1.5.0; echo "EXIT=$?"
  echo "### NATIVE GATE: docs only"; /tmp/luban513-gate-native -commits fixtures/docs-only.tsv; echo "EXIT=$?"
  echo "### NATIVE GATE: one fix"; /tmp/luban513-gate-native -commits fixtures/one-fix.tsv; echo "EXIT=$?"
} > ../raw/02-native-gate.txt 2>&1

# 每次用全新的自建子目录跑 apply/rollback，避免上一轮残留影响判据。
d="apply-$(date +%s)"
mkdir -p "$d/fixtures"
cp fixtures/*.tsv fixtures/tags.txt "$d/fixtures/"
cd "$d" || exit 1
{
  echo "### NATIVE APPLY (fresh dir $d)"; /tmp/luban513-gate-native -apply; echo "EXIT=$?"
  echo "### CHANGELOG SHA"; sha256sum CHANGELOG.md
  echo "### ROLLBACK"; /tmp/luban513-gate-native -rollback; echo "EXIT=$?"
  echo "### AFTER ROLLBACK"; ls CHANGELOG.md 2>&1 || echo "CHANGELOG.md 不存在，已回到 apply 前状态"
} > ../../raw/03-native-apply-rollback.txt 2>&1
cd ../.. || exit 1

# 远程 Docker：golang:1.24-alpine 编译并跑；go run 会包退出码，故先 go build 再跑二进制。
{
  echo "### REMOTE DOCKER golang:1.24-alpine"
  docker run --rm -v /root/luban513-20261216:/w -w /w golang:1.24-alpine sh -c '
    go version
    GO111MODULE=off go vet ./principle ./production && echo VET_OK || exit 1
    GO111MODULE=off go run principle/main.go
    GO111MODULE=off go build -o /tmp/gate production/main.go || exit 1
    cd production
    echo "### DOCKER GATE good"; /tmp/gate; echo "EXIT=$?"
    echo "### DOCKER GATE bad"; /tmp/gate -commits fixtures/bad-commit.tsv; echo "EXIT=$?"
    echo "### DOCKER GATE no-migration"; /tmp/gate -commits fixtures/no-migration.tsv; echo "EXIT=$?"
    echo "### DOCKER GATE trust-git-sort"; /tmp/gate -trust-git-sort; echo "EXIT=$?"
    echo "### DOCKER GATE expect"; /tmp/gate -expect v1.5.0; echo "EXIT=$?"
    echo "### DOCKER GATE docs-only"; /tmp/gate -commits fixtures/docs-only.tsv; echo "EXIT=$?"
  '
} > "$R/04-remote-docker-all.txt" 2>&1

# 真实 git 排序实验：只在自建目录里建临时仓库，不动远程既有对象。
mkdir -p git-sort && cd git-sort || exit 1
git init -q 2>/dev/null
git config user.email gate@example.com
git config user.name gate
printf 'first\n' > a.txt
git add a.txt && git commit -qm init
for t in v1.0.0 v1.3.0 v1.4.0-rc.1 v1.4.0-rc.2 v1.4.0; do git tag -a "$t" -m "$t"; done
{
  echo "### REAL GIT TAG SORT (git 2.43.0)"
  echo "--- git tag ---"; git tag
  echo "--- git tag --sort=v:refname ---"; git tag --sort=v:refname
  echo "--- git for-each-ref --sort=-v:refname | head -1 ---"
  git for-each-ref --sort=-v:refname --format='%(refname:short)' refs/tags | head -1
  echo "--- semver 结论：v1.4.0（正式版 > rc.2） ---"
} > ../raw/05-real-git-sort.txt 2>&1
cd .. || exit 1

echo "REMOTE_VERIFY_DONE"

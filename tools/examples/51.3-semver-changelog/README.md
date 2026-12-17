# 51.3-semver-changelog：把版本承诺变成可计算的门禁

配套节：[51.3 语义化版本与变更日志：承诺、判定、留痕](../../../v2/L5-工程效能/51-版本与协作/51.3-语义化版本与变更日志.md)。

两层演示都在本目录：

- `principle/main.go`：原理版，纯标准库，固定输入把 semver.org 2.0.0 §11 的八条版本排成一条链，并验证 build metadata 不参与比较。
- `production/main.go`：生产版，读提交账本（TSV）与 tag 列表，按 Conventional Commits 算下一个版本、生成 changelog；默认 dry-run，`-apply` 才写 `CHANGELOG.md`，`-rollback` 恢复。

## 跑法

```bash
cd tools/examples/51.3-semver-changelog
GO111MODULE=off go vet ./principle ./production
GO111MODULE=off go run principle/main.go
GO111MODULE=off go build -o /tmp/luban513-gate production/main.go
cd production
/tmp/luban513-gate                                              # 合法：exit 0
/tmp/luban513-gate -commits fixtures/bad-commit.tsv             # 坏提交：exit 2
/tmp/luban513-gate -commits fixtures/no-migration.tsv           # breaking 无迁移说明：exit 3
/tmp/luban513-gate -trust-git-sort                              # 模拟字符串序选 tag：exit 3
/tmp/luban513-gate -expect v1.5.0                               # 版本号核对失败：exit 4
/tmp/luban513-gate -commits fixtures/docs-only.tsv              # 只有文档：exit 7
/tmp/luban513-gate -commits fixtures/one-fix.tsv                # 只修 bug：exit 0，v1.4.1
```

注意：`go run` 会把子程序的非零退出码包成 1，失败路径必须先 `go build` 成二进制再执行。

远程 Ubuntu（只写自建目录 `/root/luban513-20261216/`，容器全部 `--rm`）：

```bash
scp -r . root@189.24.91.75:/root/luban513-20261216/
ssh root@189.24.91.75 'sh /root/luban513-20261216/remote-verify.sh'
```

`remote-verify.sh` 先在远程原生 Go 上跑完全部夹具，再在远程 Docker `golang:1.24-alpine` 容器里编译并跑同一组夹具，最后在自建临时 git 仓库里验证 `git tag --sort=v:refname` 的真实排序行为。回显拉回 `raw/`。

## 真实回显

- `raw/00-env.txt`：远程环境 Ubuntu 24.04.1 / 内核 6.8.0-48 / Go 1.24.5 / Docker 29.10.2 / git 2.43.0；源码 sha256 `9630ae63…` / `5af1794c…`。
- `raw/01-native-principle.txt`：远程原生 Go 原理版输出，八条版本链 + build 不参与比较，exit 0。
- `raw/02-native-gate.txt`：远程原生七条路径：`good` 0、`bad` 2、`no-migration` 3、`trust-git-sort` 3、`expect` 4、`docs-only` 7、`one-fix` 0。合法路径关键数字：`COMMITS=7 BREAKING=1 FEAT=3 FIX=2`，`VERSION=v1.4.0 -> v2.0.0`。
- `raw/03-native-apply-rollback.txt`：全新自建子目录里 `-apply` 写 `CHANGELOG.md`（sha256 `ab81754a1d6f…`），`-rollback` 恢复为「文件不存在」，两条路径 exit 0。
- `raw/04-remote-docker-all.txt`：远程 Docker `golang:1.24-alpine`（go1.24.13）同一组夹具，退出码与结论与原生逐字一致。
- `raw/05-real-git-sort.txt`：真实 git 2.43.0：`git tag --sort=v:refname` 把 `v1.4.0` 排在 `v1.4.0-rc.1/2` 之前；`for-each-ref --sort=-v:refname | head -1` 取到 `v1.4.0-rc.2`，而 semver 正确结论是 `v1.4.0`。
- `raw/06-local-principle.txt` / `raw/07-local-gate.txt`：本机 Go 1.27.1/darwin 交叉验证，核心 15 行与远程逐字一致。

## 边界与未验证项

- `fixtures/*.tsv` 是**可复现的提交账本样例**，不是从某个真实仓库导出；换成自己的仓库时，字段仍按 `type|scope|bang|subject|migration` 五列填。
- 门禁只实现「Conventional Commits → 版本号 + changelog 分组」这条链，不替代 semantic-release / release-please 的完整发布流程，也不做 npm/Go proxy 的实际推送。
- `semantic-release`、`release-please`、`git-cliff`、`GoReleaser` 的具体版本行为**未在本次实机验证**，正文只给选型口径，不编造它们的输出。
- 编辑器写入 UTF-8 TSV 可能在文件头加 BOM；生产版已剥掉 BOM，否则第一行会被误判为非法提交。

# 38.9 安全开发示例

对应正文：`v2/L3-质量属性/38-安全/38.9-安全开发.md`。

这个目录故意保留两类问题，方便读者亲手看到“工具到底报了什么”：源码里的 SQL 字符串拼接，以及被调用到的旧版 `golang.org/x/text` 漏洞函数。**不要把 `production/` 代码复制到真实服务。**

## 前置

- Go 1.27.1（本机实测为 macOS/arm64）。
- 把 Go 工具目录加进 PATH：`export PATH="$(go env GOPATH)/bin:$PATH"`。
- gosec 钉在 v2.30.0，govulncheck 钉在 v1.11.0：

```bash
go install github.com/securego/gosec/v2/cmd/gosec@v2.30.0
go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
```

`gosec -version` 在 `go install` 路径下会打印 `Version: dev`；真实版本用 `go version -m $(command -v gosec)` 核对，里面会显示 `mod github.com/securego/gosec/v2 v2.30.0`。

## 原理版：三个可独立跑的子命令

```bash
cd tools/examples/38.9-security-development
go run . cost   # 1000 个假想缺陷在五道闸里的成本账
go run . sast   # 教学版静态扫描：找 SQL 拼接
go run . dast   # 教学版动态扫描：对临时 HTTP 服务发两个请求
```

`cost` 的参数是演示假设，不是行业统计；改参数后汇总数会变。`sast` 故意只做逐行字符串匹配，真实 SAST 请用生产版的 gosec。`dast` 用 `httptest.NewServer` 起临时服务，不需要数据库。

## 生产版：一次会失败的门禁

```bash
cd tools/examples/38.9-security-development
chmod +x scripts/run-gate.sh
PATH="$(go env GOPATH)/bin:$PATH" ./scripts/run-gate.sh
printf 'GATE=%s\n' "$?"
```

预期看到 gosec 的 `G202 (CWE-89)` 和 govulncheck 的 `GO-2020-0015`，脚本返回 1。完整回显见 `raw/raw.txt`。

回退模式：

```bash
PATH="$(go env GOPATH)/bin:$PATH" SECURITY_GATE=report-only ./scripts/run-gate.sh > /tmp/luban389-report-only.txt 2>&1
printf 'RESULT=%s\n' "$?"
```

问题照打印，但脚本返回 0，适合新规则先 `report-only` 两周再决定是否阻断。

## 修复验证（在临时副本中做）

不改本目录的“故意留错”状态。复制到 `/tmp` 后：

```bash
cp -R tools/examples/38.9-security-development /tmp/luban389-fixed
cd /tmp/luban389-fixed
go get golang.org/x/text@v0.3.3
# 再把 production/main.go 的拼接查询改成：
# rows, err := db.Query("SELECT id FROM users WHERE name = ?", name)
PATH="$(go env GOPATH)/bin:$PATH" ./scripts/run-gate.sh
```

实测 gosec 与 govulncheck 都返回 0，回显见 `raw/raw.txt` 最后一节。

## 文件说明

- `main.go`：原理版程序，含 `cost`、`sast`、`dast` 三个子命令。
- `production/main.go`：故意留错的服务，供 SAST 与 SCA 扫描。
- `scripts/run-gate.sh`：默认阻断、`report-only` 可退的门禁脚本。
- `raw/raw.txt`：本机原始回显与漂移说明。

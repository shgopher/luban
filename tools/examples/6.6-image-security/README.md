# 6.6 镜像安全与扫描 · 示例区

对应正文：[6.6 镜像安全与扫描](../../../v2/L0-运行时底座/6-容器技术/6.6-镜像安全与扫描.md)。

## 环境（钉死）

- 远程 Ubuntu 24.04.1 LTS，内核 6.8.0-48-generic，Docker 29.10.2，Go 1.24.5。
- 扫描器：`aquasec/trivy:0.58.1`（容器跑，缓存卷 `luban66-trivy-cache`）。
- 签名：`cosign` v2.4.1（Linux amd64 二进制，本地仓库实验关掉了透明日志校验）。
- 仓库：本机 `registry:2`，只监听 `127.0.0.1:5000`；全部镜像与容器为本实验新建。

## 目录

- `principle/triage/main.go` + `fixture.json`：分诊三问的最小实现（有补丁吗 → 在运行镜像吗 → 路径可达吗）。
- `principle/admission/main.go` + `cases.json`：准入判定 20 行，五个用例。
- `run-remote.sh`：在远程 Ubuntu 上按同一顺序复跑（需要已安装 Docker 与 Go；脚本只创建自己的目录 / 容器 / 卷）。
- `raw/`：远程真实回显，逐条对应正文。

## 复跑

在远程机器上执行（不会触碰既有容器、镜像或仓库内容）：

```bash
bash run-remote.sh
```

原理版不需要 Docker，任意有 Go 的机器都能跑：

```bash
go run principle/triage/main.go principle/triage/fixture.json
for i in 0 1 2 3 4; do
  jq -c ".[$i]" principle/admission/cases.json > principle/admission/case.json
  go run principle/admission/main.go principle/admission/case.json
done
```

## 真实输出（关键几行）

扫描门禁（`raw/gate-alpine320.txt`）：

```text
alpine:3.20 (alpine 3.20.10)
Total: 2 (HIGH: 2, CRITICAL: 0)
│ musl │ CVE-2026-107891 │ HIGH │ fixed │ 1.2.5-r3 │ 1.2.5-r4 │
gate_exit=1
```

换基础镜像后（`raw/gate-clean-sbom.txt`、`raw/clean-candidates.txt`）：

```text
gcr.io/distroless/static-debian12:nonroot (debian 12.15)
Total: 0 (HIGH: 0, CRITICAL: 0)
exit=0
```

SBOM（`raw/alpine320.spdx.json`）：`spdxVersion=SPDX-2.3`，`packages=16`，含 `busybox`、`apk-tools`、`ca-certificates-bundle` 等。

签名与 tag 覆盖（`raw/app3-immutable-rollback.txt`）：

```text
signed_digest=sha256:6e9d1333cbe9d9fc95b4631a5c32bc727c467e6942a5137b9c488bcf4baf196d
# 覆盖可变 tag v1 后
Error: no signatures found          ← 验 v1，退出码 10
# 验不可变引用 v1-signed
Verification for localhost:5000/luban66/app3:v1-signed --
The following checks were performed on each of these signatures:
verify_rollback_exit=0
```

原理版分诊（`raw/principle-go.txt`）：

```text
CVE-2026-107891  HIGH     runtime  true  -> FIX_NOW_7天
CVE-DEMO-003     CRITICAL runtime  true  -> MITIGATE_评估可达性
FIX_NOW=2 SCHEDULE=1 MITIGATE=1 BUILDER=1 GATE_IGNORE=1
```

## 浮动说明

- CVE 库按天更新，同一镜像 tomorrow 可能扫出不同数量；正文只引用本次钉死版本与日期的回显，复跑时以 `raw/` 为准。
- `CVE-DEMO-*` 是构造的分诊输入，不是真实漏洞编号；真实的那条是 `CVE-2026-107891`。
- 本地仓库验签加了 `--insecure-ignore-tlog`，因为实验环境没有公网透明日志；生产上不要加这个开关。
- `alpine:3.22` 扫出 7 条 HIGH，说明「换更新的 tag」不等于「更少漏洞」；正文用 distroless 作对照，未把 3.22 当成修复方案。

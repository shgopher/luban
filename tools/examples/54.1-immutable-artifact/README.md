# 54.1 不可变制品 · 示例区

对应节：[54.1 不可变制品](../../../v2/L5-工程效能/54-制品与部署/54.1-不可变制品.md)

本目录把正文里两组实测证据做成可复跑脚本：① 内容哈希与同名 tag 核对器（Go）；② 构建可复现实验 + cosign 签名验签（远程 Docker）。

## 环境

- 核对器：远程 Ubuntu 24.04，Go 1.24.5（`go1.24.5 linux/amd64`）。sha256 是纯内容哈希，与 Go 版本、操作系统无关，任何环境结果一致。
- 构建实验：远程 Docker 29.10.2 + `golang:1.24-alpine`，`CGO_ENABLED=0`、`-trimpath`、`GOTOOLCHAIN=local`。
- 签名验签：远程 Docker + `gcr.io/projectsigstore/cosign:v2.4.1`（Go 1.22.7）。

## 跑法

### ① 核对器（原理版，本机或远程均可）

```bash
cd principle
go run main.go        # 期望退出码 1：prod 的 digest 不是测试过的那一个
```

真实输出：`raw/checker-remote-native.txt`。三段输出：同一份源码算出同一个 digest；同名 tag 被推两次指向两个 digest；prod 的字节与 staging 不一致，退出码 1。

### ② 构建可复现实验（远程 Docker）

在远程机器准备 `go.mod`（`module demo/order`）+ `main.go`（含 `var version = "dev"`），然后：

```bash
# 同输入两次
docker run --rm -v $PWD:/w -w /w -e GOTOOLCHAIN=local -e CGO_ENABLED=0 \
  golang:1.24-alpine sh -c 'go build -trimpath -o r1 . && sha256sum r1 | cut -c1-16; \
  go build -trimpath -o r2 . && sha256sum r2 | cut -c1-16'
# 注入一个版本变量
docker run --rm -v $PWD:/w -w /w -e GOTOOLCHAIN=local -e CGO_ENABLED=0 \
  golang:1.24-alpine sh -c 'go build -trimpath -ldflags "-X main.version=1.2.0" -o rv . && sha256sum rv | cut -c1-16'
```

真实输出：`raw/reproduce-build.txt`。同输入两次都是 `8db62da16759988a`；换目录仍相同；注入 `version=1.2.0` 变成 `7586a45914206259`。

### ③ cosign 签名与验签（远程 Docker）

```bash
IMG=gcr.io/projectsigstore/cosign:v2.4.1
W=$PWD/cosign-wk; mkdir -p "$W"; chmod 777 "$W"; cd "$W"
echo "hello immutable artifact" > artifact.bin
docker run --rm -v "$W":/work -w /work -e COSIGN_PASSWORD=testpass \
  "$IMG" generate-key-pair
docker run --rm -v "$W":/work -w /work -e COSIGN_PASSWORD=testpass \
  "$IMG" sign-blob --key cosign.key --tlog-upload=false \
  --output-signature artifact.sig artifact.bin
docker run --rm -v "$W":/work -w /work "$IMG" \
  verify-blob --key cosign.pub --signature artifact.sig \
  --insecure-ignore-tlog=true artifact.bin     # Verified OK, exit 0
# 篡改后
echo evil >> artifact.bin
docker run --rm -v "$W":/work -w /work "$IMG" \
  verify-blob --key cosign.pub --signature artifact.sig \
  --insecure-ignore-tlog=true artifact.bin     # invalid signature, exit 1
```

真实输出：`raw/cosign-sign-verify.txt`。

## 浮动说明

- ②③ 的 sha256 与签名是**本目录固定输入**下的结果；换源码、换内容、换 Go/cosign 版本都会变。正文引用的是这一组固定输入，复跑请照抄这里的输入。
- ① 的 sha256 由 `treeDigest` 对「相对路径 + 长度 + 内容」计算，不含时间戳与属主，故任何环境一致；只有改了 `build()` 写进去的字节才会变。
- 生产环境用 keyless 签名（OIDC 身份）而非本地私钥；本示例用本地私钥是为了在没有 registry/OIDC 的情况下也能完整演示签与验的字节级行为。
- `--tlog-upload=false`、`--insecure-ignore-tlog=true` 只用于离线演示；生产应上传透明日志并去掉这两个开关，用 `cosign verify` 校验身份。

# 69.5-ota：固件升级的三件保命事

[69.5 固件升级-OTA](../../../v2/L4-组件与技术/69-物联网/69.5-固件升级-OTA.md) 的配套代码，分两层：

- `principle/`：原理版，纯 Go 标准库，无网络运行。演示清单签名（ed25519）、固件 SHA256、断点续传拼接、A/B 试启动回滚。
- `prod/`：生产版，真实 `nginx:1.26-alpine` 静态源（支持 Range 的 8080 源 + 关闭 Range 的 `/norange/` 路径）+ Go 设备端代理，跑通断点续传、验签拒绝、三条失败路径、A/B 回滚与退路。

## 前置

本机有 Docker，且已有（或能拉取）`golang:1.27.1-bookworm` 与 `nginx:1.26-alpine` 两个镜像。

## 一条命令全跑

```bash
cd tools/examples/69.5-ota
bash run.sh
```

`run.sh` 先在 `--network none` 容器里跑原理版，再跑 `prod/deploy_check.sh`；生产版创建的容器 `luban695-nginx` 与 docker 网络 `luban695-net` 在结束时删除（`prod/teardown.sh` 可单独清理）。

## 真实输出（远程 Ubuntu Docker 29.10.2 + go1.27.1 + nginx 1.26.3）

原理版（`raw/01-principle-docker.txt`）：

```text
固件 4096 B，sha256=6b1d4bfe25f0144686cade6a6f77f222e6ef929b949a9d688e418d56dd3af609
验签(原清单): true
验签(改 version): false
篡改固件: 期望 6b1d4bfe… 实际 ff77dd78… 一致=false
续传拼接: 1024+3072=4096 哈希一致=true
Stage(B, 2.3.0): active=A pending=B attempts=0
第 1 次启动失败: 继续待启动 attempts=1 version=2.3.0
第 2 次启动失败: 回滚 active=A pending="" version=2.2.9
再次升级并启动成功: active=B version=2.3.0
```

生产版（`raw/02-prod-nginx.txt`）关键几行：

```text
HTTP/1.1 206 Partial Content
Content-Length: 159744
Content-Range: bytes 102400-262143/262144
...
HTTP 请求 1 次，状态码=[206]，ResumedFrom=102400，本次拉取 159744/262144 B，Truncated=false，Saw416=false
已暂存到备用分区 B：active=A 旧版本=2.2.9 pending=B 新版本=2.3.0 attempts=0
...
失败：清单校验失败：清单签名校验失败：拒绝升级
失败：清单校验失败：硬件版本不匹配：清单 A，本机 B
失败：清单校验失败：拒绝降级或重装：清单版本 2.3.0 不高于当前 2.3.0
...
HTTP 请求 1 次，状态码=[200]，ResumedFrom=0，本次拉取 262144/262144 B，Truncated=true，Saw416=false
...
失败：下载/校验失败：固件 SHA256 不匹配：期望 3c7762a3…，实际 4399ee5d…
...
HTTP 请求 2 次，状态码=[416 200]，ResumedFrom=0，本次拉取 131072/262144 B，Truncated=false，Saw416=true
...
启动失败（1/2）：active=A pending=B attempts=1
启动失败并回滚：active=A version=2.2.9 pending="" attempts=0
启动成功并提交：active=B version=2.3.0 pending="" attempts=0
...
批次已暂停：服务端 /pause 存在，跳过本次升级
手动回滚：active=B→A version=2.3.0→2.2.9
luban695 containers: 0
luban695 networks: 0
```

完整回显见 `raw/00-env.txt`、`raw/01-principle-docker.txt`、`raw/02-prod-nginx.txt`、`raw/03-cleanup-remote.txt`、`raw/04-go-test.txt`。

## 复现说明

- 固件用固定种子生成（`ota.Firmware`），同一份代码每次运行 SHA256 一致：原理版 4096 B 为 `6b1d4bfe…`，生产版 262144 B 为 `3c7762a3…`。
- 签名密钥同样用固定种子（演示用），生产环境私钥必须在离线签名机/HSM，设备只存公钥。
- 失败路径 5 的 416 需要「本地 `.part` 比服务端文件大」：脚本临时把服务端 `fw.bin` 截成 128 KB、本地放 200 KB `.part`，触发 416 后删 `.part` 重试，随后 SHA256 拦住旧包。
- 所有临时目录在脚本结束时删除；远程清理记录见 `raw/03-cleanup-remote.txt`。
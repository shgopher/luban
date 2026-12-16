# 6.4 Dockerfile 与构建优化 · 可复跑示例

## 这台机器上跑过什么

- 远程 Ubuntu 24.04.1 / 内核 `6.8.0-48-generic` / x86_64 / 1 vCPU，Docker `29.10.2`（BuildKit 默认），原生 Go `go1.24.5 linux/amd64`。
- 本机 macOS / Go `go1.27.1 darwin/arm64` 只跑原理版与手写键校验，用于交叉验证输出逐字一致。
- 远程只在自建目录 `/root/luban64-20261216/` 下写过文件；镜像只用 `luban64/*:20261216` 标签，容器全部 `--rm`。未删远程任何既有内容。

## 文件地图

| 文件 | 作用 |
|---|---|
| `principle/main.go` | 原理版：按「父层 key + 指令文本」手算四层 sha256 前 8 位，再演示改一行只让最后一层 MISS |
| `main.go` / `go.mod` / `go.sum` | 最小 Go 程序与锁文件；依赖 `github.com/google/uuid v1.6.0` 只为了制造一次真实下载 |
| `Dockerfile.good` | 生产版：pin digest + 依赖清单先行 + 两种缓存挂载 + 多阶段 + distroless nonroot |
| `Dockerfile.bad` | 反例：`COPY . .` 在依赖下载之前、无缓存挂载 |
| `Dockerfile.secret-bad` / `Dockerfile.secret-good` | `ENV TOKEN=...` 与 `--mount=type=secret` 的镜像 config 对照 |
| `Dockerfile.entrypoint` / `Dockerfile.shell` | exec 形式ENTRYPOINT+CMD 与 shell 形式 CMD 的字段对照 |
| `run-remote.sh` | 远程一键脚本（首次构建除外；首次全量日志单独保留） |
| `raw/*.txt` | 真实回显；正文中的数字全部能从这里找到出处 |

## 复跑步骤

把本目录拷到远程自建目录（示例路径 `/root/luban64-20261216/context`），然后：

```bash
cd /root/luban64-20261216/context
# 首次构建（冷缓存）
docker build --progress=plain -f Dockerfile.good -t luban64/good:20261216 . > raw/good-build1-full.txt 2>&1
# 第二次构建（热缓存）
bash run-remote.sh > raw/all.txt 2>&1
# 单独补的启动命令 / digest / 体积回显见 raw/extra.txt、raw/meta.txt、raw/shell-export.txt
```

只看关键行：

```bash
grep -E '^#[0-9]+ \[stage|^#[0-9]+ (CACHED|DONE|ERROR)' raw/good-build2-full.txt
grep -E 'network is unreachable|ERROR' raw/bad-build2-full.txt
```

原理版（两端逐字一致）：

```bash
go run ./principle
printf '%s' '|FROM golang:1.24-alpine' | sha256sum | cut -c1-8   # 443b1e06
```

## raw 文件速查

| 文件 | 关键结论 |
|---|---|
| `remote-all.txt` | 环境、原理版输出、三次 good 构建、两次 bad 构建、`CACHED` / 离线失败、镜像大小、运行 UID、导出文件、secret 对照 |
| `remote-extra.txt` / `shell-export.txt` | `ENTRYPOINT`+`CMD` 拼接、`--entrypoint` 覆盖、shell 形式 `CMD` 的 `/bin/sh -c` |
| `remote-meta.txt` | `docker history` 顶部三层、两个基础镜像 digest、`-s -w` 体积差 924605 字节 / 33.5511% |
| `good-build{1,2,3}-full.txt` / `bad-build{1,2}-full.txt` | 完整 BuildKit 回显，含阶段名与 step ID；正文引的 step 号以此为准 |
| `principle-local.txt` | 本机 Go 1.27.1 输出，与远程 Go 1.24.5 的 `remote-all.txt` 第 7–16 行逐字一致 |

## 可选清理（只在用户明确要求时执行）

下面命令只删本示例自己创建的资源，执行前请自己再核对一遍名字：

```bash
docker rmi luban64/good:20261216 luban64/good-v2:20261216 luban64/bad:20261216 luban64/secret-bad:20261216 luban64/secret-good:20261216 luban64/ep:20261216 luban64/shell:20261216
rm -rf /root/luban64-20261216
```

正文里的「已验证」只指上面这台远程机器；换机器后请按本节命令重跑，不要直接照抄数字。

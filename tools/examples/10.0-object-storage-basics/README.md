# 10.0-object-storage-basics：这一节所有命令的可跑环境

[10.0 对象存储上手：bucket、对象与预签名](../../../v2/L0-运行时底座/10-存储基础设施/10.0-对象存储上手.md) 的两层演示。

**重要背景（2026-12 实测）**：MinIO 社区版已经停止在 Docker Hub 发布镜像，`dl.min.io` 的下载链接返回 `HTTP 410`。本节的全部回显来自一台真实的 Ubuntu 24.04 Linux 服务器，二进制从 GitHub Releases 的**固定版本资产**下载并用 SHA256 校验。旧教程里的 `docker run minio/minio` 现在会报 `pull access denied`，别再照抄。

## 目录

| 文件 | 是什么 |
|---|---|
| `src/main.go` | 原理版：53 行 Go，一个把对象存成本地文件的最小 HTTP 服务 + HMAC 预签名校验 |
| `src/go.mod` | 原理版的 module 文件 |
| `principle-raw.txt` | 原理版的原始输出（PUT 成功、方法/签名/过期三种 403） |
| `raw.txt` | 生产版的原始输出（远程 Linux 服务器上的 MinIO + mc 全流程） |
| `run.sh` | 一键跑生产版的脚本（在 Linux 机器上执行；含下载校验、起、连、验、退） |
| `remote-principle-20261214.txt` | 2026-12-14 本机 Go 1.27 与远程 Go 1.24.5 复跑原理版的完整回显 |
| `raw-rerun-20261214.txt` | 2026-12-14 远程 Ubuntu 上修正下载链接后复跑生产版的回显 |

## 原理版怎么跑（Go 1.22 及以上，无需装任何组件）

```bash
cd src
go run .                      # 输出一条带签名的 PUT URL 并监听 127.0.0.1:19100
# 另开终端：
curl -X PUT 'http://127.0.0.1:19100/photo-backup/note.txt?exp=<上一步的exp>&sig=<上一步的sig>&body=hello'
curl -w '\nHTTP=%{http_code}\n' 'http://127.0.0.1:19100/photo-backup/note.txt?exp=<exp>&sig=<把首位改成0>'
```

签名是对 `方法\n路径\n过期秒数` 做 HMAC-SHA256，密钥只在服务端。换方法、改签名、改过期时间都会让签名对不上；改过期时间到过去则直接判过期。这就是预签名 URL 的全部秘密——**它把「谁允许操作」编码进一串校验码里，而不是存一份会话**。

## 生产版怎么跑（Linux 服务器）

```bash
# 需要：Ubuntu 24.04、root、能访问 github.com、端口 9000/9001 空闲
WORK=/opt/minio-demo10 ./run.sh   # 约 1 分钟；下载固定版本并校验，跑完删自建桶、停服务，数据目录保留供检查
```

正文里所有 `mc` 命令与回显都出自 `raw.txt`，可逐条对照。笔记：

- `src/go.mod` 钉在 `go 1.22`：本机 Go 1.27.1 与远程 Go 1.24.5 都能直接 `go run`；原先写成 `1.27.1` 会让 1.24 远端拒绝编译，已在 2026-12-14 复核并修正。
- `mc cp --part-size 5MiB` 在这个版本**不存在**（`raw.txt` 保留了原文报错）；分片由 `mc cp` 自动做，证据是 25 MiB 对象的 ETag 带 `-2` 后缀。
- 预签名下载用 `mc share download` 生成 URL，再 `curl` 匿名 GET；改签名一位得到 `SignatureDoesNotMatch`，`--expire 1s` 等 3 秒得到 `Request has expired`。
- 生命周期用 `mc ilm rule add --expire-days 7 --prefix tmp/`；`mc stat` 里 `ILM: Enabled` 是启用判据。
- 三条失败路径都在 `raw.txt`：密码错（`SignatureDoesNotMatch`）、桶名大写（`Bucket name contains invalid characters`）、端口没监听（`connection refused`）。

## 为什么用一台远程 Linux 服务器而不是本机 Docker

- MinIO 镜像已从 Docker Hub 下架， DaoCloud 镜像站也不再提供；`dl.min.io` 的官方下载返回 410。
- 正文要教的是「在真机器上跑通」：远程 Ubuntu 24.04 + systemd 可直接复用生产写法；本机 macOS 只保留原理版。
- 这台服务器的公网 IP 和凭据仅用于实测，正文里所有地址都写成 `127.0.0.1`，读者不会依赖具体机器。

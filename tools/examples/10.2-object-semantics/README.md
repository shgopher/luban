# 10.2 对象存储语义

对应正文：[10.2 对象存储语义：整体替换、条件写、ETag、分片上传、list 分页、删除幂等](../../v2/L0-运行时底座/10-存储基础设施/10.2-对象存储语义.md)

## 目录

| 文件 | 是什么 |
|---|---|
| `src/main.go` | 原理版：Go 标准库写的最小 HTTP 对象服务，PUT 整份替换 / `If-None-Match: *` / ETag / list 分页 / DELETE 幂等 |
| `src/go.mod` | 原理版 module 文件（Go 1.21 起） |
| `principle-raw.txt` | 原理版本机原始输出（Go 1.27.1） |
| `raw/remote-principle.txt` | 原理版远程原始输出（Ubuntu 24.04.1 / Go 1.24.5），与上一份逐字一致，sha1 `dd2abec32ce5caf6f8eca0856fe01a541a352e2f` |
| `run.sh` | 生产版：固定版本 MinIO + mc + curl SigV4，装 / 起 / 连 / 验 / 退 |
| `raw/raw.txt` | 生产版远程原始输出（含 SHA256 校验、412 / 404 / 204、分片 ETag、三次分页回包） |

## 原理版怎么跑

```bash
cd src
go run .          # 不需要装 MinIO，输出五组真实回显
```

输出在 `principle-raw.txt`：两次 PUT 的 ETag 从 `5d41402a…` 变成 `7d793037…`；已存在 key 的条件写得到 412；`aaa` / `bbb` 两片 ETag 是 `77416637…30-2`；分页三次分别是 `[p/a1 p/a2]`、`[p/a3 p/a4]`、`[p/a5]`；DELETE 两次都是 204，之后 GET 是 404。

## 生产版怎么跑

```bash
# 需要：Ubuntu 24.04、root、github.com 可达、19000/19001 空闲
bash run.sh
```

版本钉死：MinIO `RELEASE.2025-09-07T16-13-09Z`、mc `RELEASE.2025-08-13T08-35-41Z`，下载后核对官方 `.sha256sum`。资产文件名只带日期部分（`minio.linux-amd64.RELEASE.2025-09-07T16-13-09Z`），因为发布标签本身已经带 `RELEASE.`；重复拼会得到 404。

`curl --aws-sigv4 'aws:amz:us-east-1:s3'` 让 curl 按 S3 规则给请求签名，因此条件写、分页、DELETE、HEAD 都直接打真实 S3 API，不依赖任何 Go SDK。

### 本次实测的关键数字

- 小对象 `hello\n` 的 ETag：`b1946ac92492d2347c6235b4d2611184`；改成 `world\n` 后：`591785b794601e212b260e25925636fd`。
- 24 MiB 文件（前 16 MiB `a`、后 8 MiB `b`）整份 MD5：`c98aee76e6250748876f611723249f9c`；服务端 ETag：`8340955a0ede38a618e0b4964cce0563-2`，与本地用两片 MD5 复算的 `derived ETag` 逐字一致。
- 5 个 key `p/k1`…`p/k5` 用 `max-keys=2` 分三次列完，`IsTruncated` 依次 `true`、`true`、`false`；游标每次都不同，不能写死。
- 失败路径：条件写已存在 `HTTP=412`（响应体 `PreconditionFailed`）；DELETE 后 HEAD `HTTP=404`。
- 可退：脚本收尾只 `kill` 自己启动的进程，没有删除远程任何桶、对象、文件或既有容器。桶 `sem102` 留在原地供核对；读者自行清理时用 `mc rb --force local/sem102`，先确认桶里没有需要的数据。

## 哪些没验证

单对象 5 TB、单次 PUT 5 GB、每片 5 MB–5 GB、最多 10,000 片这些上限来自文档口径，本次没有撞线；版本控制下的删除、跨地域复制后 list 的一致性、权限拒绝、桶数量上限均缺相应环境，正文已标「未验证 + 缺什么条件」。

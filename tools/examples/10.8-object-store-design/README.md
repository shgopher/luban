# 10.8 对象存储系统设计

对应正文：[10.8 对象存储系统设计](../../v2/L0-运行时底座/10-存储基础设施/10.8-对象存储系统设计.md)

## 目录

| 文件 | 是什么 |
|---|---|
| `src/main.go` | 原理版：只用两个 Go `map`，演示「数据先落盘、元数据后提交」、覆盖写产生孤儿、GC 回收 |
| `src/go.mod` | 原理版 module 文件（Go 1.21 起） |
| `principle-raw.txt` | 原理版本机原始输出（Go 1.27.1 / macOS arm64） |
| `raw/remote-principle.txt` | 原理版远程原始输出（Ubuntu 24.04.1 / Go 1.24.5），与本机逐字一致，sha1 `c45224e4b10994f4f2cdb80d11768fd1642604f9` |
| `run.sh` | 生产版：固定版本 MinIO + mc + curl SigV4，装 / 起 / 连 / 验 / 退 |
| `raw/raw.txt` | 生产版远程原始回显（含 SHA256 校验、404/400/403、分片 ETag 本地复算、完成上传后 200） |

## 原理版怎么跑

```bash
cd src
go run .          # 不需要 MinIO，输出十步真实回显
```

关键数字：`alpha` 提交前 GET 是 `NOT_FOUND`；提交后是 `hello (5 bytes)`；崩溃留下的 `d-b` 与覆盖后变孤儿的 `d-a` 共 2 块被 GC 回收；最终 `blobs=1 meta=1`。十步输出在两端逐字一致。

## 生产版怎么跑

```bash
# 需要：Ubuntu 24.04、root、github.com 可达、19002/19003 空闲
bash run.sh
```

版本钉死：MinIO `RELEASE.2025-09-07T16-13-09Z`、mc `RELEASE.2025-08-13T08-35-41Z`，下载后核对官方 `.sha256sum`。本次实测 published 与 actual 逐字一致。对象键每次带 Unix 秒后缀，重跑不会把上一次的对象误当成「已提交」。

`curl --aws-sigv4 'aws:amz:us-east-1:s3'` 让 curl 按 S3 规则给请求签名；完整分片 API（初始化、上传分片、错误完成、正确完成、读取）都直接打真实 S3 接口，不依赖 SDK。

### 本次实测的关键数字

- 分片内容 `hello `（6 字节）的分片 ETag：`f814893777bcc2295fff05f00e508da6`，正好是这 6 字节的 MD5。
- 把分片 ETag 的 16 字节再取 MD5 得 `875ddeafb76eca4041e9437988c57cc6`，拼上 `-1` 就是对象 ETag `875ddeafb76eca4041e9437988c57cc6-1`，与服务端完成上传回包、`GET` 响应头、`mc stat` 三处逐字一致。
- 上传分片后、完成前：`GET /design108/<key>` 是 `404 NoSuchKey`；错误 ETag 完成是 `400 InvalidPart`，之后 GET 仍是 `404`；正确完成后 `GET` 是 `200`，`Content-Length: 6`，正文 `[hello ]`。
- 匿名 GET 私有桶：`403 AccessDenied`；桶名 `Bad_Name`：`mc: <ERROR> ... Bucket name contains invalid characters`。
- 可退：脚本收尾只 `kill` 自己启动的进程，`design108` 桶与对象都原样保留；恢复服务重新执行启动命令即可。没有删除远程任何既有容器、镜像、文件、目录或实验产物。

## 口径来源

- AWS S3 multipart upload limits：<https://docs.aws.amazon.com/AmazonS3/latest/userguide/qfacts.html>（48.8 TiB、10,000 片、每片 5 MiB–5 GiB）。
- AWS S3 2020-12-01 强一致公告：<https://aws.amazon.com/blogs/aws/amazon-s3-update-strong-read-after-write-consistency/>（GET / PUT / LIST 均强一致）。
- ListObjectsV2 API：<https://docs.aws.amazon.com/AmazonS3/latest/API/API_ListObjectsV2.html>（每次最多 1,000 个 key）。

## 哪些没验证

单对象 48.8 TiB、单次 PUT 5 GiB、每片 5 MiB–5 GiB、最多 10,000 片这些上限来自 AWS 官方文档，本次没有撞线；跨区域复制延迟、版本控制下的删除标记、EC 4+2 的真实重建耗时、纠删码跨机架放置均缺相应环境，正文已标「未验证 + 缺什么条件」。

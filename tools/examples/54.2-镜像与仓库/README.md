# 54.2 镜像与仓库：可复跑示例

对应节：[54.2 镜像与仓库](../../../v2/L5-工程效能/54-制品与部署/54.2-镜像与仓库.md)

## 环境

- 远程 Ubuntu 24.04，x86_64，1 vCPU / 1.9 GiB；Docker 29.10.2；Go 1.24.5。
- 全部验证在 Docker 容器里做；只创建 `luban542-*` 临时容器和 `/tmp/luban542` 目录，脚本结尾停掉临时容器（`--rm` 自动删除）。服务器上原有容器、镜像、数据未改动。
- `ci-secret` 只是回环地址上的一次性测试口令，不是生产凭据。

## 目录

- `manifest_digest.go`：原理版。GET registry 的 manifest，比对响应头 `Docker-Content-Digest` 与本地 SHA-256，并做「加一个换行」的反向验证。
- `verify_remote.sh`：生产版。启动钉死版本的 `registry:2.8.3`，开启 basic auth，跑匿名拉取、错密码、tag 覆盖、按 digest 回滚、删 tag 后 GC。
- `raw-principle.txt`：原理版真实回显（2026-12-17）。
- `raw.txt`：生产版完整真实回显（2026-12-17）。

## 跑法

在能连到 Docker daemon 的 Linux 主机上：

```bash
docker run -d --rm --name luban542-reg -p 127.0.0.1:5000:5000 registry:2.8.3
docker pull alpine:3.20
docker tag alpine:3.20 127.0.0.1:5000/demo/alpine:3.20
docker push 127.0.0.1:5000/demo/alpine:3.20
go run manifest_digest.go

bash verify_remote.sh
```

`verify_remote.sh` 依赖 `python3 -c 'import bcrypt'`（生成测试账号的 bcrypt 哈希）、`curl`、`docker`。

## 真实输出摘要

- 原理版：`header=sha256:c64c687c…e0483b5e computed=… OK`；追加一个换行得到 `50c850f8…b8b06 MISMATCH`。
- 生产版：匿名请求 401；错密码 401；首次 push `c64c687c…`；同 tag 覆盖后变 `d1a8d0a4…`；按旧 digest 仍拉得到；删 tag 后 GC 把旧 digest 的 blob 也删了；再按 tag 请求 404。

## 会浮动的部分

- 每次 push 的 manifest 里包含时间戳注释时，digest 可能不同；这里用固定版本 `alpine:3.20`，本次实测的字节稳定。
- bcrypt 盐每次不同，`htpasswd` 文件内容会变，但登录结果一致。
- GC 具体删哪几个 blob 取决于当次推送过的镜像；以 `raw.txt` 为准，不要抄这里的数字当通用值。

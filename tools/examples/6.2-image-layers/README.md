# 6.2 镜像与分层、写时复制 · 示例区

对应节：[6.2 镜像与分层、写时复制](../../../v2/L0-运行时底座/6-容器技术/6.2-镜像与分层、写时复制.md)

## 原理版（`main.go`）

不需要 Docker、不需要 root：用真实文件复刻「上层遮蔽下层 / whiteout 标记 / copy-up 整文件拷贝」三条规则。

```bash
cd tools/examples/6.2-image-layers
go run main.go
```

真实回显：`raw/local-go1.27.txt`（本机 go1.27.1 darwin/arm64）、`raw/remote-go1.24-native.txt`（远程 go1.24.5 linux/amd64）、`raw/remote-docker-go1.24.txt`（远程 `golang:1.24-alpine` 容器，go1.24.13）。三处程序输出逐字一致，sha1 `144d5f38bb1acc99b235dc3f0fd646739abc9974`（远端文件去掉 `go version` 行后比对；程序不打印临时目录名，所以没有路径浮动）。

边界：这是**规则的最小实现**，不是内核 overlay 挂载；看不到 `mountinfo` 里的 `lowerdir/upperdir/workdir`。真 overlay 的挂载参数由生产版验证。

## 生产版（远程 Ubuntu + Docker）

环境钉死：Ubuntu 24.04.1 LTS x86_64、Docker 29.10.2（构建器 buildkit）、基础镜像 `busybox:1.36`（id `sha256:73aaf090…`）、驱动 `overlayfs`。

- 全部原始回显：`raw/remote-docker-ubuntu.txt`。
- 有效结论段落：`L17-L24`（镜像大小与 `docker history`）、`L43-L44`（tag 指向变化）、`L67-L72`（init 层路径与 commit 不含 hosts 修改）、`L75-L78`（whiteout `.wh.big.bin`）、`L80-L90` 与 `L92-L96`（copy-up：upperdir 上 20MB+1 字节，`docker diff` 显示 `C /data.bin`）。
- raw 里保留了两次失败尝试（大写仓库名被拒、Docker 29 不再暴露 `GraphDriver.Data`），它们是真实排错过程；最终结论只引用上面列出的有效段落。

复跑要点（远程服务器自建目录 `/root/luban62-20261216/`，容器一律 `--rm`）：

```bash
# 两层：先建 40MB 文件，再在另一层删
FROM busybox:1.36
RUN dd if=/dev/zero of=/big.bin bs=1M count=40 2>/dev/null
RUN rm -f /big.bin

# 一层：同一条 RUN 里生成并删除
FROM busybox:1.36
RUN dd if=/dev/zero of=/big.bin bs=1M count=40 2>/dev/null && rm -f /big.bin
```

```bash
docker image inspect luban62/two:20261216 --format '{{.Size}} {{len .RootFS.Layers}}'
docker save luban62/two:20261216 -o save/two.tar
# OCI 布局：层是 blobs/sha256/<hash>，gzip 压缩；从 manifest.json 取 Layers 列表
tar -xOf save/two.tar blobs/sha256/e5fc6899… > save/last-layer.bin
tar -tf save/last-layer.bin        # => .wh.big.bin
docker exec <container> sh -c "grep ' - overlay ' /proc/self/mountinfo"
docker diff <container>            # => C /data.bin
```

## 浮动说明

- 镜像字节数取决于基础镜像版本与 Docker 版本；本区数字只在钉死的 `busybox:1.36` + Docker 29.10.2 下成立。差值 41,988,413 字节 ≈ 40MiB + 元数据，正是被跨层 `rm` 留下的那份。
- copy-up 的 20,971,520 → 20,971,521 是精确值：20MiB 文件追加 1 字节，与容器/宿主机无关。
- 快照编号（1755/1756/1762 等）是远程 Docker 运行时分配的，重跑会变；正文只把它们当路径示例，不当结论。
- `page cache` 共享只讲机制，本区未测页数；要测需 root 读取两个容器PID的页表并保持负载稳定，属于「未验证 + 缺条件」。

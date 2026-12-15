# 10.1 块存储 / 文件存储 / 对象存储：可复跑证据

对应节：[10.1 块存储 / 文件存储 / 对象存储](../../../v2/L0-运行时底座/10-存储基础设施/10.1-块存储-文件存储-对象存储.md)。

## 原理版（本机 macOS Go 1.27.1，远程 Ubuntu Go 1.24.5 各跑一次）

```bash
cd tools/examples/10.1-storage-semantics/principle
go run main.go
```

`raw-local.txt` 与 `raw-remote.txt` 是两端的真实回显，去掉 `REMOTE_PRINCIPLE_DONE` 后逐字一致（三行 sha1 均为 `8e4fd94c…`）。程序只用标准库，开临时目录写入真实文件，不依赖任何中间件。

## 生产版（远程 Ubuntu 24.04.1 LTS，内核 6.8.0-48-generic）

版本钉死：nfs-kernel-server `1:2.6.4-3ubuntu5.1`、fio `3.36`、SeaweedFS `4.57`、mc `RELEASE.2025-08-13T08-35-41Z`、Go `1.24.5`。

一次性准备（只创建、不删除）：

```bash
bash prod/setup.sh          # root：装包、下载二进制、起 systemd 服务、挂 NFS
bash prod/run.sh            # 跑三层演示；raw.txt 是它的真实回显
```

`setup.sh` 里下载链接固定到版本号；若目标机器已有同名服务或挂载点，先自行避开，脚本不会覆盖或删除已有数据。

## 回显里哪些数会漂

- `loop device` 的编号、`df` 的块设备名：取决于当时哪个 loop 空闲。
- fio 的 `IOPS` / `BW` / `clat`：同机同配置多次跑也会浮动；判据是「4K 随机读有 IOPS 量级」，不是具体数值。
- 500 个空文件的创建/枚举毫秒数：缓存状态不同会漂；判据是「文件数 500，枚举要遍历元数据」。
- 对象列表里的时间戳：每次 PUT 都变。

不漂的部分（正文逐字引用）：块存储 before/after 的 16 个字节、`mount` 的 wrong fs type、NFS 目录结构与两个 5 bytes、`os.Rename` 的 `invalid cross-device link`、对象三个 GET 值、`PATCH -> 405`、缺对象报错。

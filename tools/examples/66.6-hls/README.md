# 66.6-hls：流媒体处理（转码 / HLS / 直播推拉流）

[66.6 流媒体处理](../../../v2/L4-组件与技术/66-即时通信与音视频/66.6-流媒体处理.md) 的配套代码、实测脚本与原始日志。

## 目录

- `code/`：macOS 本机（macOS 15.6 / Apple Silicon arm64 8 核 / ffmpeg 9.0.2，2026-11-21）的原始实验脚本和日志，正文里的 1080p 码率阶梯、GOP 对齐、软硬编、延迟、RTMP 录制数据来自这里。
- `principle/main.go`：32 行 Go 原理版切片模拟器，只依赖标准库；规则是「遇到关键帧且距上一片 ≥ 切片时长就封片」。真实运行输出见 `raw/linux-principle-go.txt`，和 `raw/linux-ffmpeg-7.1.txt` 的 ffmpeg 切片时长逐片对齐（尾片 0.9333 为浮点舍入）。
- `linux-verify/`：远程 Ubuntu（Linux 6.8 x86_64 / 1 vCPU 共享 / 1968MB / Docker 29.10.2 / ffmpeg 7.1 静态镜像 `mwader/static-ffmpeg:7.1`，2026-12-18）的复验脚本，对应日志 `raw/linux-ffmpeg-7.1.txt`、`raw/linux-ffmpeg-7.1-fix.txt`。
- `production/`：远程 Ubuntu Docker 里跑通的生产链路：`bluenviron/mediamtx:1.22.1`（RTMP 接入 + 自带 HLS）+ `mwader/static-ffmpeg:7.1`（推流、两档转码、直通回退）+ `nginx:1.26-alpine`（分发），配置在 `production/mediamtx.yml`，启动与故障演练在 `production/run_remote_prod.sh`，清理在 `production/teardown_remote.sh`，原始日志见 `raw/linux-prod-mediamtx.txt`、`raw/linux-prod-teardown.txt`。
- `raw/`：全部原始输出。macOS 与 Linux 两组数据的环境不同，正文分开标注，不能直接横向比绝对耗时。

## 跑法

### 1. 原理版（任意有 Go 的机器）

```bash
cd tools/examples/66.6-hls/principle
go run main.go
```

在远程 Docker 的复现方式（`--network none` 不联网）：

```bash
docker run --rm --network none -v "$PWD/tools/examples/66.6-hls/principle:/w" -w /w golang:1.27.1-bookworm go run main.go
```

### 2. macOS 原始实验（需要本机 ffmpeg + Python）

```bash
cd tools/examples/66.6-hls/code
bash gen_source.sh      # 生成 1080p30 片源（约 60MB，不入库）
bash exp_a_ladder_hls.sh
python3 parse_hls.py    # 解析 m3u8，统计每片时长、TARGETDURATION、std
```

`out/`（HLS 切片、录制 flv 等几百 MB 媒体文件）未入库，按脚本重新生成；正文引用的 708,397B / 22,020,096B 可在生成后 `ls -l` 复核。

### 3. 远程 Linux Docker 复验（ffmpeg 7.1）

把 `linux-verify/exp_ffmpeg.sh`、`exp_ffmpeg_fix.sh` 拷到远程主机，先拉镜像：

```bash
docker pull mwader/static-ffmpeg:7.1
```

脚本会用 `testsrc2` + `sine` 生成 12 秒 640×360/30fps/2 秒 GOP 的轻量源，重跑 GOP 四组、TS vs fMP4、一次解码两档和编码器预读延迟；原始输出在 `raw/linux-ffmpeg-7.1*.txt`。

### 4. 远程生产链路（MediaMTX + ffmpeg + nginx）

```bash
# 在远程 Ubuntu 上，把 production/、principle/ 等拷到 /root/luban666 后：
bash production/run_remote_prod.sh   # 依次起 MediaMTX、nginx、推流端、转码端，实跑输出、两条失败路径、直通回退
bash production/teardown_remote.sh   # 删除本轮 luban666-* 容器、网络、镜像和 /root/luban666
```

端口用 39935/39888/39080，避开共享主机上已占用的 18080/28080；全部绑在 `127.0.0.1`，只用于本机验证。

## 关键实测数字（与正文一致）

| 项目 | macOS 9.0.2（1080p30 60s 源） | Linux 7.1（640×360/30fps 12s 源） |
|---|---|---|
| GOP 对齐四组 | 2s/4s 稳定，错位组 TARGETDURATION 升到 3/4、抖动 | 同结构复现：g1/g2 TARGET2，g3 TARGET3，g4 TARGET4 |
| TS vs fMP4 | TS 20MB / fMP4 18MB；`init.mp4` 840B，拼接 2.066667s | `init.mp4` 828B，`ffprobe init.mp4` 输出 `duration=N/A size=828`，拼接 2.000000s / 83,476B |
| 两档 HLS | 1080p 首片 5,948,040B(+16%)，720p 首片 2,984,437B(+14%) | master `BANDWIDTH=576784/291776`，`RESOLUTION=640x360/320x180` |
| 软硬编 | x264 中位 28.07s / 2.14×，VideoToolbox 15.97s / 3.76×；CPU 秒比 2.02× | — |
| 预读延迟 | 默认 2.76s vs zerolatency 1.87s（差 0.89s） | 默认 4.32s vs zerolatency 3.38s（差 0.94s，含 Docker 启动约 1s） |
| 生产链路 | — | MediaMTX 1.22.1 + ffmpeg 7.1 + nginx 1.26.3：4s 可取 2 片列表；第二路推流退出码 255；停转码后列表冻结在 `MEDIA-SEQUENCE:4` / `seg_009.ts`；直通 6s 恢复 |

预读延迟的旧稿曾把 `rc-lookahead=40` 写成「约 1.3 秒」，实际 ffmpeg 默认 `rc_lookahead=10`、`bframes=3`，正文已改为实测值并说明绝对值受机器和 Docker 启动影响。

## 注意

- 生产链路验证的是「组件能串起来、故障和回退成立」，不是吞吐：远程机器 1 vCPU 共享（load average 约 21），分辨率压到 360p/180p，容量规划要用 macOS 那组 CPU 秒数或按 57.1 的方法自己压测。
- MediaMTX 1.22.1 默认 `overridePublisher: true`，`mediamtx.yml` 显式设 `false`，否则第二路推流会顶掉第一路。
- 清理脚本内 `docker images -q` 那行带两个镜像参数会报 usage，不影响后续删除和计数，原始回显已留档。
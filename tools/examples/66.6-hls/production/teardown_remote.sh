#!/usr/bin/env bash
# 66.6 远程实验收尾：删除本轮容器、网络、本轮拉取的镜像与数据目录（不动其他任务的容器/镜像）
set -uo pipefail
echo "=== 清理前 ==="
docker ps -a --filter name=luban666- --format "{{.Names}}\t{{.Status}}\t{{.Image}}" || true
docker images --format "{{.Repository}}:{{.Tag}}\t{{.ID}}\t{{.Size}}" | grep -E "static-ffmpeg|mediamtx|nginx:1.26" || true
df -h / | tail -1

echo
echo "=== 删除本轮容器与网络 ==="
for c in $(docker ps -aq --filter name=luban666-); do docker rm -f "$c" >/dev/null 2>&1 && echo "removed container $c"; done
docker network rm luban666-net 2>&1 || true

echo
echo "=== 删除本轮拉取镜像（保留原有 golang/nginx 镜像） ==="
docker rmi mwader/static-ffmpeg:7.1 bluenviron/mediamtx:1.22.1 2>&1 | grep -E "Deleted|Untagged|Error|No such" | head -8

echo
echo "=== 删除本轮数据目录 /root/luban666 ==="
du -sh /root/luban666 2>/dev/null || true
rm -rf /root/luban666
ls -d /root/luban666 2>&1 || true

echo
echo "=== 清理后 ==="
echo "剩余 luban666-* 容器: $(docker ps -a --filter name=luban666- -q | wc -l)"
echo "本轮镜像是否存在: $(docker images -q mwader/static-ffmpeg:7.1 bluenviron/mediamtx:1.22.1 | wc -l) 个（应为 0）"
docker images --format "{{.Repository}}:{{.Tag}}" | grep -E "golang:1.27|nginx:1.26" || true
df -h / | tail -1
echo "=== TEARDOWN DONE $(date -u +%FT%TZ) ==="
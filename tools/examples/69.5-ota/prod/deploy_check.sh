#!/usr/bin/env bash
# 生产版：nginx 1.26 静态源（支持/不支持 Range 两套）+ Go 设备端代理，
# 跑通断点续传、验签、三条失败路径、A/B 回滚与退路。容器/网络由本脚本创建并在结束时删除。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
NET="luban695-net"
NG="luban695-nginx"
IMAGE_GO="golang:1.27.1-bookworm"
IMAGE_NGINX="nginx:1.26-alpine"
RUN_DIR="$(mktemp -d /tmp/luban695.XXXXXX)"
WEB="$RUN_DIR/web"
DEVICE_DIR="$RUN_DIR/device"
BIN_DIR="$RUN_DIR/bin"

cleanup() {
  docker rm -f "$NG" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
}
cleanup
trap cleanup EXIT

# 在 golang 容器里执行设备端代理，容器接入与 nginx 同一个 docker 网络。
DEV() {
  docker run --rm --network "$NET" -v "$RUN_DIR:/state" -w /state "$IMAGE_GO" /state/bin/device "$@"
}

expect_fail() { # 预期失败命令：打印退出码，不让 set -e 中断脚本
  set +e
  "$@"
  local rc=$?
  set -e
  echo "exit=$rc"
}

echo "== 环境 =="
docker --version
docker image inspect --format '{{index .RepoTags 0}} {{.Id}}' "$IMAGE_GO" | cut -c1-72
docker image inspect --format '{{index .RepoTags 0}} {{.Id}}' "$IMAGE_NGINX" | cut -c1-72
docker run --rm --network none "$IMAGE_GO" go version
docker run --rm --entrypoint nginx "$IMAGE_NGINX" -v 2>&1

echo
echo "== 编译设备端代理，并在无网络容器里跑测试 =="
mkdir -p "$BIN_DIR" "$WEB" "$DEVICE_DIR"
CACHE_DIR="${LUBAN695_GOCACHE:-$RUN_DIR/gocache}"
mkdir -p "$CACHE_DIR"
docker run --rm --network none -v "$ROOT_DIR:/src:ro" -v "$BIN_DIR:/out" -v "$CACHE_DIR:/gocache" -e GOCACHE=/gocache -w /src "$IMAGE_GO" \
  sh -c 'gofmt -l . && GOPROXY=off go build -o /out/device ./prod && GOPROXY=off go test ./...'

echo
echo "== 生成确定性固件与签名清单（正常源 + 关闭 Range 的 /norange 源） =="
docker network create "$NET" >/dev/null
DEV gen -web /state/web -version 2.3.0 -size 262144 -base http://luban695-nginx:8080
DEV gen -web /state/web -prefix norange -version 2.3.0 -size 262144 -base http://luban695-nginx:8080/norange

echo
echo "== 启动 nginx 1.26（8080 正常 Range；/norange/ 路径关闭 Range） =="
docker run -d --name "$NG" --network "$NET" \
  -v "$WEB:/usr/share/nginx/html:ro" \
  -v "$SCRIPT_DIR/nginx.conf:/etc/nginx/nginx.conf:ro" \
  "$IMAGE_NGINX" >/dev/null
for _ in $(seq 1 50); do
  if docker exec "$NG" curl -fsS http://127.0.0.1:8080/fw/2.3.0/manifest.json >/dev/null 2>&1; then
    break
  fi
  sleep 0.2
done

echo
echo "== 主流程 A：看服务端是否真的支持 Range =="
docker exec "$NG" curl -sS -D - -o /dev/null -r 102400- http://127.0.0.1:8080/fw/2.3.0/fw.bin \
  | tr -d '\r' | grep -iE 'HTTP/|accept-ranges|content-range|content-length'

echo
echo "== 主流程 B：第一次下载断在 102400 B，第二次从断点续传 =="
mkdir -p "$DEVICE_DIR/first"
set +e
DEV download -base http://luban695-nginx:8080 -state /state/device/first/state.json -dest /state/device/first -interrupt-after 102400
echo "第一次 exit=$?"
set -e
echo "第一次后 .part=$(stat -c %s "$DEVICE_DIR/first/fw.bin.part") B"
DEV download -base http://luban695-nginx:8080 -state /state/device/first/state.json -dest /state/device/first
echo "第一次升级后 state: $(cat "$DEVICE_DIR/first/state.json")"
echo "正式固件大小：$(stat -c %s "$DEVICE_DIR/first/fw.bin") B"

echo
echo "== 失败路径 1：清单被改一个字段（version），验签必须拒绝 =="
cp "$WEB/fw/2.3.0/manifest.json" "$WEB/fw/2.3.0/manifest.tampered.json"
sed -i 's/"version":"2.3.0"/"version":"9.9.9"/' "$WEB/fw/2.3.0/manifest.tampered.json"
expect_fail DEV download -base http://luban695-nginx:8080 -manifest manifest.tampered.json \
  -state /state/device/tamper/state.json -dest /state/device/tamper

echo
echo "== 失败路径 2：签名合法，但硬件版本不匹配 / 拒绝降级 =="
expect_fail DEV download -base http://luban695-nginx:8080 -hw-rev B \
  -state /state/device/hw/state.json -dest /state/device/hw
expect_fail DEV download -base http://luban695-nginx:8080 -current 2.3.0 \
  -state /state/device/ver/state.json -dest /state/device/ver

echo
echo "== 失败路径 3：服务端关闭 Range（返回 200）→ 截断 .part 从头重下 =="
mkdir -p "$DEVICE_DIR/norange"
set +e
DEV download -base http://luban695-nginx:8080/norange -state /state/device/norange/state.json -dest /state/device/norange -interrupt-after 102400
echo "第一次 exit=$?"
set -e
echo "第一次后 .part=$(stat -c %s "$DEVICE_DIR/norange/fw.bin.part") B"
DEV download -base http://luban695-nginx:8080/norange -state /state/device/norange/state.json -dest /state/device/norange

echo
echo "== 失败路径 4：清单签名合法但 CDN 返回坏包 → SHA256 不匹配，删 .part 拒装 =="
cp "$WEB/fw/2.3.0/fw.bin" "$WEB/fw/2.3.0/fw.bad.bin"
printf '\377' | dd of="$WEB/fw/2.3.0/fw.bad.bin" bs=1 seek=100 conv=notrunc status=none
expect_fail DEV download -base http://luban695-nginx:8080 -manifest manifest.badfw.json \
  -state /state/device/badfw/state.json -dest /state/device/badfw
echo "badfw 目录内容：[$(ls -A "$DEVICE_DIR/badfw" 2>/dev/null | tr '\n' ' ')]"

echo
echo "== 失败路径 5：.part 比服务端文件大 → 416 → 删 .part 从头重试 =="
mkdir -p "$DEVICE_DIR/short"
mv "$WEB/fw/2.3.0/fw.bin" "$WEB/fw/2.3.0/fw.full.bin"
head -c 131072 "$WEB/fw/2.3.0/fw.full.bin" > "$WEB/fw/2.3.0/fw.bin"
dd if=/dev/zero of="$DEVICE_DIR/short/fw.bin.part" bs=1000 count=200 status=none
expect_fail DEV download -base http://luban695-nginx:8080 \
  -state /state/device/short/state.json -dest /state/device/short
mv "$WEB/fw/2.3.0/fw.full.bin" "$WEB/fw/2.3.0/fw.bin"
echo "short 目录内容：[$(ls -A "$DEVICE_DIR/short" | tr '\n' ' ')]"

echo
echo "== 主流程 C：A/B 试启动——连续两次失败回滚，成功则提交 =="
mkdir -p "$DEVICE_DIR/ab"
DEV download -base http://luban695-nginx:8080 -state /state/device/ab/state.json -dest /state/device/ab
DEV boot -state /state/device/ab/state.json -result fail -max 2
DEV boot -state /state/device/ab/state.json -result fail -max 2
echo "两次失败后 state: $(cat "$DEVICE_DIR/ab/state.json")"
echo "再次升级并启动成功："
DEV download -base http://luban695-nginx:8080 -state /state/device/ab/state.json -dest /state/device/ab
DEV boot -state /state/device/ab/state.json -result ok -max 2
echo "提交后 state: $(cat "$DEVICE_DIR/ab/state.json")"

echo
echo "== 可退 1：服务端放一个 /pause 文件，整批设备跳过升级 =="
touch "$WEB/pause"
DEV download -base http://luban695-nginx:8080 -state /state/device/ab/state.json -dest /state/device/ab
rm -f "$WEB/pause"

echo
echo "== 可退 2：A/B 手动回滚，启动指针切回旧分区 =="
DEV rollback -state /state/device/ab/state.json
echo "最终 state: $(cat "$DEVICE_DIR/ab/state.json")"

echo
echo "== 清理 =="
cleanup
trap - EXIT
bash "$SCRIPT_DIR/teardown.sh"
rm -rf "$RUN_DIR"
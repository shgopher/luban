#!/bin/sh
# 在 Linux 上用真实 Go HTTP 服务 + strace 观察 sendfile 有没有发生。
# 用法：cd <本目录> && sh trace-demo.sh
set -u

cd "$(dirname "$0")" || exit 1

echo "== 环境 =="
uname -sr
go version
strace -V 2>&1 | head -1
curl --version | head -1

echo "== 载荷 =="
test -f payload.bin || head -c 12582912 /dev/zero | tr '\000' 'A' > payload.bin
echo -n "bytes=" && wc -c < payload.bin | tr -d ' '
echo -n "sha1=" && sha1sum payload.bin | awk '{print $1}'

echo "== 网卡 scatter-gather（SG-DMA 的前提）=="
ifname=$(ip -4 route show default | sed -n 's/.*dev \([^ ]*\).*/\1/p' | head -1)
if [ -n "$ifname" ]; then
  echo "default_if=$ifname"
  ethtool -k "$ifname" 2>/dev/null | grep -i 'scatter-gather' || echo "ethtool 读不到 $ifname：未验证"
else
  echo '找不到默认网卡：未验证'
fi

go build -o zcserver server.go || exit 1

# run_case <日志标签> <server 模式> <端口> <是否发 Range 请求>
run_case() {
  label="$1"
  mode="$2"
  port="$3"
  rangemode="$4"

  strace -f -qq -e trace=sendfile,read,write,openat,close \
    -o "trace-$label.log" ./zcserver -mode "$mode" \
    -addr "127.0.0.1:$port" -file ./payload.bin >"server-$label.log" 2>&1 &
  pid=$!

  i=0
  while [ "$i" -lt 100 ]; do
    if curl -sf -o /dev/null "http://127.0.0.1:$port/healthz"; then break; fi
    i=$((i + 1))
    sleep 0.05
  done

  if [ "$rangemode" = "yes" ]; then
    curl -s -H 'Range: bytes=0-1023' -o /dev/null \
      -w "HTTP=%{http_code} bytes=%{size_download}\n" \
      "http://127.0.0.1:$port/file"
  else
    curl -s -o /dev/null -w "HTTP=%{http_code} bytes=%{size_download}\n" \
      "http://127.0.0.1:$port/file"
  fi

  child=$(pgrep -P "$pid" | head -1)
  [ -n "$child" ] && kill -TERM "$child" 2>/dev/null
  kill -TERM "$pid" 2>/dev/null
  wait "$pid" 2>/dev/null

  sf=$(grep -c 'sendfile(' "trace-$label.log" || true)
  fd=$(grep -m1 'payload.bin' "trace-$label.log" | sed -n 's/.*= \([0-9][0-9]*\).*/\1/p')
  if [ -n "$fd" ]; then
    rd=$(grep -c "read($fd," "trace-$label.log" || true)
  else
    rd="NA"
  fi
  wfd=$(grep -m1 'sendfile(' "trace-$label.log" | sed -n 's/.*sendfile(\([0-9][0-9]*\),.*/\1/p')
  if [ -z "$wfd" ]; then
    wfd=$(grep -m1 'write([0-9][0-9]*, "HTTP/1.1' "trace-$label.log" | sed -n 's/.*write(\([0-9][0-9]*\),.*/\1/p')
  fi
  if [ -n "$wfd" ]; then
    wr=$(grep -c "write($wfd," "trace-$label.log" || true)
  else
    wr=0
  fi
  echo "$label sendfile=$sf payload_fd=${fd:-NA} payload_read=$rd socket_fd=${wfd:-NA} socket_write=$wr"
}

echo "== 路径一：原样发送 =="
run_case plain plain 38080 no

echo "== 路径二：gzip 改写，数据必须进用户态 =="
run_case gzip gzip 38081 no

echo "== 路径三：强制关闭 io.ReaderFrom，退回缓冲拷贝 =="
run_case nowrap nowrap 38082 no

echo "== 路径四：单段 Range 请求（仍是 ServeFile）=="
run_case range plain 38083 yes

echo "== 进程清理核查 =="
ps -eo pid,args | grep '[z]cserver' || echo 'no zcserver left'

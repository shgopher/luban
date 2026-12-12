#!/usr/bin/env bash
# 生产版：在 Ubuntu 24.04 上把最小 gRPC 服务交给 systemd，跑通调用与失败路径。
set -uo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
export PATH=/opt/go1.27.1/bin:/root/go/bin:$PATH
cd "$ROOT"

echo '$ /opt/go1.27.1/bin/go version'
/opt/go1.27.1/bin/go version
echo '$ /usr/local/bin/protoc --version'
/usr/local/bin/protoc --version
echo '$ /usr/local/bin/grpcurl -version'
/usr/local/bin/grpcurl -version
echo '$ /root/go/bin/protoc-gen-go --version'
/root/go/bin/protoc-gen-go --version
echo '$ /root/go/bin/protoc-gen-go-grpc --version'
/root/go/bin/protoc-gen-go-grpc --version

echo '$ go build -o bin/hello-server ./server'
go build -o bin/hello-server ./server
echo '(no output means success)'
echo '$ go build -o bin/hello-client ./client'
go build -o bin/hello-client ./client
echo '(no output means success)'

sed "s#/opt/luban-grpc-42.0/minimal#$ROOT#g" "$ROOT/hello-grpc.service" > /etc/systemd/system/hello-grpc.service
echo '$ systemctl daemon-reload'
systemctl daemon-reload
echo '$ systemctl enable --now hello-grpc'
systemctl enable --now hello-grpc 2>&1 || true
sleep 1
echo '$ systemctl is-active hello-grpc'
systemctl is-active hello-grpc || true
echo '$ systemctl status hello-grpc --no-pager -l | head -12'
systemctl status hello-grpc --no-pager -l 2>&1 | head -12 || true

echo '$ grpcurl -plaintext 127.0.0.1:50051 list'
grpcurl -plaintext 127.0.0.1:50051 list || true
echo '$ grpcurl -plaintext 127.0.0.1:50051 describe hello.v1.Greeter'
grpcurl -plaintext 127.0.0.1:50051 describe hello.v1.Greeter || true
echo '$ grpcurl -plaintext -d '"'"'{"name":"Ada"}'"'"' 127.0.0.1:50051 hello.v1.Greeter/SayHello'
grpcurl -plaintext -d '{"name":"Ada"}' 127.0.0.1:50051 hello.v1.Greeter/SayHello || true
echo '$ ./bin/hello-client -name Ada'
./bin/hello-client -name Ada || true

echo '--- 失败路径 1：服务没起，连不上 ---'
echo '$ systemctl stop hello-grpc'
systemctl stop hello-grpc || true
echo '$ systemctl is-active hello-grpc'
systemctl is-active hello-grpc || true
echo '$ ./bin/hello-client -name Ada -timeout 2s'
./bin/hello-client -name Ada -timeout 2s || true
echo '$ grpcurl -plaintext 127.0.0.1:50051 list'
grpcurl -plaintext 127.0.0.1:50051 list || true

echo '--- 失败路径 2：服务端拒绝 ---'
echo '$ systemctl start hello-grpc'
systemctl start hello-grpc || true
sleep 1
echo '$ ./bin/hello-client -name ""'
./bin/hello-client -name '' || true

echo '--- 失败路径 3：客户端 deadline 到期 ---'
echo '$ ./bin/hello-client -name slow -timeout 500ms'
./bin/hello-client -name slow -timeout 500ms || true
echo '$ grpcurl -plaintext -max-time 0.5 -d '"'"'{"name":"slow"}'"'"' 127.0.0.1:50051 hello.v1.Greeter/SayHello'
grpcurl -plaintext -max-time 0.5 -d '{"name":"slow"}' 127.0.0.1:50051 hello.v1.Greeter/SayHello || true
echo '$ journalctl -u hello-grpc -n 4 --no-pager'
journalctl -u hello-grpc -n 4 --no-pager || true

echo '--- 失败路径 4：关掉反射，Stub 仍能调 ---'
echo '$ ./bin/hello-server -addr 127.0.0.1:50053 -reflection=false &'
./bin/hello-server -addr 127.0.0.1:50053 -reflection=false >"$ROOT/reflection-off.log" 2>&1 &
PID=$!
sleep 1
echo '$ grpcurl -plaintext 127.0.0.1:50053 list'
grpcurl -plaintext 127.0.0.1:50053 list || true
echo '$ ./bin/hello-client -addr 127.0.0.1:50053 -name Ada'
./bin/hello-client -addr 127.0.0.1:50053 -name Ada || true
kill "$PID" 2>/dev/null || true
wait "$PID" 2>/dev/null || true

echo '--- 退：停服务、取消开机自启、删单元 ---'
echo '$ systemctl disable --now hello-grpc'
systemctl disable --now hello-grpc 2>&1 || true
echo '$ rm /etc/systemd/system/hello-grpc.service && systemctl daemon-reload'
rm -f /etc/systemd/system/hello-grpc.service
systemctl daemon-reload
echo '$ systemctl is-active hello-grpc'
systemctl is-active hello-grpc || true

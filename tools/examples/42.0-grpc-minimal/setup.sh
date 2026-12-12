#!/usr/bin/env bash
# 在 Ubuntu 24.04 x86_64 上安装本节钉死的工具版本。需要 root。
set -euo pipefail

GO_VERSION=1.27.1
PROTOC_VERSION=36.2
GRPCURL_VERSION=1.9.4
PROTOC_GEN_GO_VERSION=v1.36.3
PROTOC_GEN_GO_GRPC_VERSION=v1.5.1

if [[ "$(id -u)" != "0" ]]; then
  echo "请用 root 运行：sudo bash setup.sh" >&2
  exit 1
fi

mkdir -p /root/go/bin
cd /tmp

curl -fsSL -o "go${GO_VERSION}.linux-amd64.tar.gz" \
  "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz"
rm -rf "/opt/go${GO_VERSION}"
tar -C /opt -xzf "go${GO_VERSION}.linux-amd64.tar.gz"
mv /opt/go "/opt/go${GO_VERSION}"

curl -fsSL -o "protoc-${PROTOC_VERSION}-linux-x86_64.zip" \
  "https://github.com/protocolbuffers/protobuf/releases/download/v${PROTOC_VERSION}/protoc-${PROTOC_VERSION}-linux-x86_64.zip"
unzip -oq "protoc-${PROTOC_VERSION}-linux-x86_64.zip" -d /usr/local

curl -fsSL -o "grpcurl_${GRPCURL_VERSION}_linux_x86_64.tar.gz" \
  "https://github.com/fullstorydev/grpcurl/releases/download/v${GRPCURL_VERSION}/grpcurl_${GRPCURL_VERSION}_linux_x86_64.tar.gz"
tar -xzf "grpcurl_${GRPCURL_VERSION}_linux_x86_64.tar.gz" -C /usr/local/bin grpcurl

export PATH="/opt/go${GO_VERSION}/bin:/root/go/bin:$PATH"
GOBIN=/root/go/bin go install "google.golang.org/protobuf/cmd/protoc-gen-go@${PROTOC_GEN_GO_VERSION}"
GOBIN=/root/go/bin go install "google.golang.org/grpc/cmd/protoc-gen-go-grpc@${PROTOC_GEN_GO_GRPC_VERSION}"

echo "=== versions ==="
"/opt/go${GO_VERSION}/bin/go" version
/usr/local/bin/protoc --version
/usr/local/bin/grpcurl -version
/root/go/bin/protoc-gen-go --version
/root/go/bin/protoc-gen-go-grpc --version

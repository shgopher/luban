#!/usr/bin/env bash
# 只在本脚本自建目录安装 kind/kubectl，不碰系统已有的任何东西。
set -euo pipefail
R=/root/luban76-verify-20261215
mkdir -p "$R/bin" "$R/kube"
if [ ! -x "$R/bin/kind" ]; then
  curl -fsSL --noproxy '*' -o "$R/bin/kind" https://github.com/kubernetes-sigs/kind/releases/download/v0.26.0/kind-linux-amd64
  chmod +x "$R/bin/kind"
fi
if [ ! -x "$R/bin/kubectl" ]; then
  curl -fsSL --noproxy '*' -o "$R/bin/kubectl" https://dl.k8s.io/release/v1.31.0/bin/linux/amd64/kubectl
  chmod +x "$R/bin/kubectl"
fi
"$R/bin/kind" version
"$R/bin/kubectl" version --output=yaml

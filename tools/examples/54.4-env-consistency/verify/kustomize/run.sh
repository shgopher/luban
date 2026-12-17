#!/bin/sh
# 在 alpine:3.20 容器内执行；/work 挂载本目录。
set -u
apk add --no-cache curl tar gzip >/dev/null
curl -fsSL https://github.com/kubernetes-sigs/kustomize/releases/download/kustomize%2Fv5.4.3/kustomize_v5.4.3_linux_amd64.tar.gz | tar xz -C /usr/local/bin kustomize
curl -fsSL https://github.com/mikefarah/yq/releases/download/v4.44.3/yq_linux_amd64 -o /usr/local/bin/yq
chmod +x /usr/local/bin/yq
echo "kustomize=$(kustomize version)"
echo "yq=$(yq --version)"

extract_images() {
  kustomize build "$1" > /tmp/rendered.yaml
  yq '.. | select(has("image")) | .image' /tmp/rendered.yaml | sort -u
}

echo
echo '$ kustomize build overlays/staging > /tmp/staging.yaml'
echo '$ yq ... /tmp/staging.yaml | sort -u'
extract_images /work/overlays/staging > /tmp/staging.images
cat /tmp/staging.images

echo
echo '# 失败路径：prod overlay 指的是另一份镜像'
extract_images /work/overlays/prod-bad > /tmp/prod-bad.images
echo '$ diff staging.images prod-bad.images'
diff -u /tmp/staging.images /tmp/prod-bad.images
echo "rc=$?"

echo
echo '# 修复后：prod overlay 指回同一份 digest'
extract_images /work/overlays/prod > /tmp/prod.images
echo '$ diff staging.images prod.images'
diff -u /tmp/staging.images /tmp/prod.images
echo "rc=$?"

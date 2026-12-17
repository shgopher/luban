#!/usr/bin/env bash
# 远程 Ubuntu + Docker 验证脚本：registry:2.8.3 鉴权 / tag 覆盖 / digest 回滚 / GC
# 只创建 luban542-* 临时容器与 /tmp/luban542 目录；不动服务器上既有资源。
set -u
REG_HOST=127.0.0.1:5001
USER='robot$ci'
PASS='ci-secret'

echo '### 0 environment'
uname -a
docker version --format 'docker={{.Server.Version}}'
go version

echo '### 1 start pinned registry with basic auth'
mkdir -p /tmp/luban542/auth
HASH=$(python3 -c 'import bcrypt; print(bcrypt.hashpw(b"ci-secret", bcrypt.gensalt()).decode())')
printf '%s:%s\n' "$USER" "$HASH" > /tmp/luban542/auth/htpasswd
cat > /tmp/luban542/registry.yml <<'YAML'
version: 0.1
log:
  fields:
    service: registry
storage:
  filesystem:
    rootdirectory: /var/lib/registry
  delete:
    enabled: true
auth:
  htpasswd:
    realm: basic-realm
    path: /auth/htpasswd
http:
  addr: :5000
YAML
docker rm -f luban542-regauth >/dev/null 2>&1 || true
docker run -d --rm --name luban542-regauth -p 127.0.0.1:5001:5000 \
  -v /tmp/luban542/auth:/auth:ro \
  -v /tmp/luban542/registry.yml:/etc/docker/registry/config.yml:ro \
  registry:2.8.3
sleep 2

echo '### 2 anonymous pull is rejected'
curl -sS -i http://$REG_HOST/v2/prod/order/manifests/1.2.0 | sed -n '1,8p'

echo '### 3 wrong password is rejected'
printf '%s' 'wrong-secret' | docker login $REG_HOST -u "$USER" --password-stdin 2>&1 | tail -3

echo '### 4 authorized push'
printf '%s' "$PASS" | docker login $REG_HOST -u "$USER" --password-stdin 2>&1 | tail -1
docker tag alpine:3.20 $REG_HOST/prod/order:1.2.0
docker push $REG_HOST/prod/order:1.2.0 2>&1 | tail -4
OLD=$(curl -sS -u "$USER:$PASS" -D - -o /dev/null -H \
  'Accept: application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json' \
  http://$REG_HOST/v2/prod/order/manifests/1.2.0 | tr -d '\r' | awk -F': ' 'tolower($1)=="docker-content-digest"{print $2}')
echo "OLD_DIGEST=$OLD"

echo '### 5 overwrite the same tag with different bytes'
docker tag hello-world:latest $REG_HOST/prod/order:1.2.0
docker push $REG_HOST/prod/order:1.2.0 2>&1 | tail -4
NEW=$(curl -sS -u "$USER:$PASS" -D - -o /dev/null -H \
  'Accept: application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json' \
  http://$REG_HOST/v2/prod/order/manifests/1.2.0 | tr -d '\r' | awk -F': ' 'tolower($1)=="docker-content-digest"{print $2}')
echo "NEW_DIGEST=$NEW"
echo 'tag now resolves to:'
curl -sS -u "$USER:$PASS" -D - -o /dev/null -H \
  'Accept: application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json' \
  http://$REG_HOST/v2/prod/order/manifests/1.2.0 | grep -i 'docker-content-digest' | tr -d '\r'

echo '### 6 rollback by digest still works after tag overwrite'
docker pull $REG_HOST/prod/order@$OLD 2>&1 | tail -2

echo '### 7 delete tag and run GC'
curl -sS -o /dev/null -w 'DELETE_by_digest_http=%{http_code}\n' -X DELETE -u "$USER:$PASS" \
  http://$REG_HOST/v2/prod/order/manifests/$NEW
docker exec luban542-regauth registry garbage-collect --delete-untagged /etc/docker/registry/config.yml 2>&1 | tail -12
curl -sS -o /dev/null -w 'GET_after_delete_http=%{http_code}\n' -u "$USER:$PASS" -H \
  'Accept: application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json' \
  http://$REG_HOST/v2/prod/order/manifests/1.2.0

echo '### 8 clean up only temporary resources created here'
docker logout $REG_HOST >/dev/null 2>&1 || true
docker stop luban542-regauth >/dev/null 2>&1 || true
echo 'temporary registry stopped; --rm removes the container'

#!/bin/bash
# setup.sh —— 在一台 Ubuntu 24.04 服务器上（root）搭出「源站 + 边缘缓存」最小环境
# 用法：root 登录服务器后执行  bash setup.sh
# 幂等：重复执行会覆盖同名配置后重来
set -euo pipefail

echo "===== 1. 装 nginx（真实回显见 raw.txt 第 1 段） ====="
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y nginx golang-go >/dev/null
nginx -v

echo "===== 2. 编译并部署源站 cdn-origin ====="
GOBIN=/usr/local/bin
go build -o "$GOBIN/cdn-origin" "$(dirname "$0")/src/origin/main.go" 2>/dev/null \
  || go build -o "$GOBIN/cdn-origin" src/origin/main.go
mkdir -p /var/www/origin/no-store
printf '<html><body>banner v1 - 2026-12-12</body></html>\n' > /var/www/origin/banner.html
printf 'console.log(app v1)\n' > /var/www/origin/app.js
printf '<html><body>terms v1 (no-store)</body></html>\n' > /var/www/origin/no-store/terms.html

cat > /etc/systemd/system/cdn-origin.service <<'UNIT'
[Unit]
Description=CDN demo origin (9.00)
After=network.target

[Service]
ExecStart=/usr/local/bin/cdn-origin -addr 127.0.0.1:8080 -root /var/www/origin -ttl 10
Restart=on-failure
StandardOutput=append:/var/log/cdn-origin.log
StandardError=append:/var/log/cdn-origin.log

[Install]
WantedBy=multi-user.target
UNIT

echo "===== 3. 写边缘缓存配置（proxy_cache） ====="
cat > /etc/nginx/conf.d/cdn-edge.conf <<'CONF'
# 模拟 CDN 边缘节点：proxy_cache + 缓存键 + 命中状态头
proxy_cache_path /var/cache/nginx/cdn levels=1:2 keys_zone=cdn_edge:10m
                 max_size=100m inactive=60m use_temp_path=off;

log_format cdn '$remote_addr [$time_local] "$request" $status '
               'cache:$upstream_cache_status upstream:$upstream_addr rt:$request_time';

server {
    listen 80 default_server;
    server_name _;
    access_log /var/log/nginx/cdn-edge.log cdn;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_cache cdn_edge;
        proxy_cache_key "$scheme$proxy_host$request_uri";
        proxy_cache_valid 200 301 10m;          # 源站没给缓存头时的兜底 TTL
        proxy_cache_use_stale error timeout updating;
        add_header X-Cache-Status $upstream_cache_status always;
    }
}
CONF

echo "===== 4. 起服务并验证 ====="
rm -f /etc/nginx/sites-enabled/default
mkdir -p /var/cache/nginx/cdn && chown www-data:www-data /var/cache/nginx/cdn
nginx -t
systemctl daemon-reload
systemctl enable --now cdn-origin
systemctl restart nginx
sleep 1
systemctl is-active nginx cdn-origin
curl -s -o /dev/null -w "源站直连: %{http_code}\n" http://127.0.0.1:8080/banner.html
curl -s -o /dev/null -w "边缘入口: %{http_code}\n" http://127.0.0.1/banner.html
echo "setup 完成，接着跑 bash run.sh"

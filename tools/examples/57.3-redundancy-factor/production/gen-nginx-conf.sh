#!/bin/sh
# 生成 nginx 配置：参数是每个 AZ 的节点数，例如 `gen-nginx-conf.sh 5 4 4` 生成 13 台
set -eu
A=${1:-5}; B=${2:-4}; C=${3:-4}
upstream() {
  i=1
  while [ "$i" -le "$1" ]; do
    echo "    server luban573-$2$i:8080 max_fails=3 fail_timeout=10s;"
    i=$((i + 1))
  done
}
cat <<EOF
events {}
http {
    upstream order_svc {
$(upstream "$A" a)
$(upstream "$B" b)
$(upstream "$C" c)
    }
    server {
        listen 80;
        access_log off;
        location / {
            proxy_pass http://order_svc;
            # 连接被拒绝/超时才换下一台；503 是后端过载，原样返回给客户端
            proxy_next_upstream error timeout;
            proxy_connect_timeout 300ms;
            proxy_read_timeout 1s;
        }
    }
}
EOF
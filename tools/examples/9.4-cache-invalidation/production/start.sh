#!/bin/sh
set -e
mkdir -p /var/cache/nginx/edgeA /var/cache/nginx/edgeB
/origin -addr 127.0.0.1:8080 &
exec nginx -g 'daemon off;'

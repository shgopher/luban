#!/usr/bin/env bash
# 清理本轮创建的容器、网络和远程临时目录（镜像 alpine:3.20 / golang:1.24.5-alpine 为共享基础镜像，保留）。
set -uo pipefail
cd "$(dirname "$0")"

{
  echo '$ docker rm -f luban691-mqtt luban691-coap'
  docker rm -f luban691-mqtt luban691-coap
  echo '$ docker network rm luban691-net'
  docker network rm luban691-net
  echo '$ docker ps -a --format "{{.Names}}" | grep luban691 || echo "luban691 containers: 0"'
  docker ps -a --format '{{.Names}}' | grep '^luban691' || echo 'luban691 containers: 0'
  echo '$ docker network ls --format "{{.Name}}" | grep luban691 || echo "luban691 network: 0"'
  docker network ls --format '{{.Name}}' | grep '^luban691' || echo 'luban691 network: 0'
} > raw/06-cleanup.txt 2>&1

# 退出时只删自己创建的运行状态，然后调用方再删 /tmp/luban691
echo "teardown done: raw/06-cleanup.txt"
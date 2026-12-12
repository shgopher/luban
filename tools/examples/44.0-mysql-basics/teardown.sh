#!/usr/bin/env bash
# 退场：把实验容器、数据卷全部收干净。跑法：bash teardown.sh > raw/10-teardown.txt 2>&1
# 注意：docker rm -v 只删匿名卷，命名卷必须显式 docker volume rm
docker stop mysql44
docker rm -v mysql44
docker volume rm mysql44-data
echo '--- 确认容器已经不在：'
docker ps -a --format '{{.Names}}\t{{.Image}}\t{{.Status}}' | grep mysql44 || echo '(no mysql44 container)'
echo '--- 确认数据卷已经不在：'
docker volume ls --format '{{.Name}}' | grep mysql44-data || echo '(no mysql44-data volume)'

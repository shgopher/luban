#!/usr/bin/env bash
# 进入容器内交互式 mysql 客户端（带 mysql> 提示符）
exec docker exec -it mysql44 mysql -uroot -pLab44Root

#!/usr/bin/env bash
# 可退：删除 44.6 实验容器与实验库。
# 触发条件：实验结束且不需要保留回显；或本机 / 共享机资源紧张需要回收。
# 注意：本次实验在共享机上按约定保留了全部容器与数据，未执行本脚本。
# 用法：bash teardown.sh <host>
set -euo pipefail
HOST="${1:?usage: teardown.sh <host>}"
echo "将删除：容器 luban446-mysql（含 normaldb 全部实验表）"
echo "若这是共享服务器且他人可能用到，请先确认再执行。"
ssh -o StrictHostKeyChecking=no "root@$HOST" \
  "docker exec luban446-mysql mysql -uroot -pluban446pwd -e 'DROP DATABASE IF EXISTS normaldb;' && docker rm -f luban446-mysql"
echo "已删除 luban446-mysql 与 normaldb"

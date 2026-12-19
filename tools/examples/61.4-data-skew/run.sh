#!/usr/bin/env bash
# 一键跑 61.4 生产版：Spark 3.5.10 本地单进程容器，先跑完整场景，再跑回退模式。
# 前置：Docker 可用；镜像 apache/spark:3.5.10-python3（拉不到时设 IMG=镜像站地址）。
# 只操作 --rm 临时容器 luban614-prod / luban614-baseline，不碰别的容器。
set -euo pipefail
cd "$(dirname "$0")"
IMG="${IMG:-apache/spark:3.5.10-python3}"
docker run --rm --name luban614-prod --memory=1800m \
  -v "$PWD/app:/app" -w /app "$IMG" \
  /opt/spark/bin/spark-submit --master 'local[1]' \
  --conf spark.driver.memory=512m /app/skew_demo.py
echo "--- 回退模式（不加盐）---"
docker run --rm --name luban614-baseline --memory=1800m \
  -v "$PWD/app:/app" -w /app "$IMG" \
  /opt/spark/bin/spark-submit --master 'local[1]' \
  --conf spark.driver.memory=512m /app/skew_demo.py --mode baseline

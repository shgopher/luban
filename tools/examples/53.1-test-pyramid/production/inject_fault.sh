#!/bin/sh
# 故障注入演示：把「满 3 件 9 折」的打折逻辑改坏（改成不打折），
# 看三层里最先由哪一层、在多短时间内抓住它。
# 用法（在 production/ 下）：
#   sh inject_fault.sh apply    # 注入，备份原文件到 price.go.bak
#   sh inject_fault.sh restore  # 还原，删除备份
set -e
cd "$(dirname "$0")"

case "$1" in
  apply)
    cp price.go price.go.bak
    # 把打折分支的 sum*9/10 改成 sum（不再打折）；sed 只动这一个字面串
    sed -i 's/sum = sum \* 9 \/ 10/sum = sum/' price.go
    echo "已注入故障：打折逻辑被改坏（满 3 件不再打折）"
    ;;
  restore)
    if [ -f price.go.bak ]; then
      mv price.go.bak price.go
      echo "已还原 price.go"
    else
      echo "没有备份，无需还原" >&2
    fi
    ;;
  *)
    echo "用法：sh inject_fault.sh apply|restore" >&2
    exit 2
    ;;
esac

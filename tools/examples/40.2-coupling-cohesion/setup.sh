#!/bin/sh
# 从任意 git 仓库导出变更耦合的输入 commits.tsv：每行一个 commit，制表符分隔文件列表。
# 在书稿仓库根目录跑：sh tools/examples/40.2-coupling-cohesion/setup.sh v2
set -e
SCOPE="${1:-.}"
git -c core.quotepath=false log --format='@@%H' --name-only -- "$SCOPE" \
  | awk '/^@@/{if(n>1) print prev; prev=""; n=0; next} NF{prev=prev"\t"$0; n++} END{if(n>1) print prev}' \
  > commits.tsv
printf 'commits.tsv 已生成：%s 行（有改动的提交）\n' "$(wc -l < commits.tsv)"

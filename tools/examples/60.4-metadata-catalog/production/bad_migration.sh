#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
source ./env.sh

# 故意做一次破坏性变更：删除 dataset.owner；单事务执行，失败时整体回滚。
psqlq -q --single-transaction -c "ALTER TABLE meta.dataset DROP COLUMN owner"
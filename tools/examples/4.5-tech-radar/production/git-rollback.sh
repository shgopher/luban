#!/bin/bash
set -u
R=/root/luban45-20261216
cd "$R"
rm -rf radar-git
mkdir -p radar-git/radar
cd radar-git
git init -q
git config user.email "radar@example.com"
git config user.name "radar-demo"
cp "$R/production/radar/bad/01-vector-db.yaml" radar/
cp "$R/production/radar/bad/02-grpc.yaml" radar/
git add -A && git commit -qm "initial radar entries"
echo "===== STEP1 初始提交跑门禁（bad，预期 REJECT） ====="
"$R/gate-bin" radar; echo "step1_exit=$?"
echo "===== STEP2 改字段：向量库 L0 从 adopt 降到 assess 并补三件套 ====="
cat > radar/01-vector-db.yaml <<'EOF'
item: 向量库替换
quadrant: platforms
ring: assess
claim: 官方文档称亿级 QPS，需在自家负载下验证
applies_when: 数据量 > 1000 万条 且 召回率要求 >= 0.95
evidence: L0（官方文档 + 厂商 benchmark，暂无自家 POC）
exit:
  condition: 2 个季度内未做 POC，或社区 issue 中位响应 > 7 天
  action: 移出雷达
owner: 平台组
review_at: 2027-Q1
EOF
git add -A && git commit -qm "fix: 向量库降环并补三件套"
echo "--- 门禁（good，预期 PASS） ---"
"$R/gate-bin" radar; echo "step2_exit=$?"
echo "===== STEP3 git revert 上次修复（预期又变 REJECT，证明可退） ====="
git revert --no-edit HEAD >/dev/null 2>&1
echo "--- 门禁（revert 后，预期 REJECT） ---"
"$R/gate-bin" radar; echo "step3_exit=$?"
echo "===== git log ====="
git --no-pager log --oneline | head -5

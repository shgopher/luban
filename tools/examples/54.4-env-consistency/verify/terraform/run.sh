#!/bin/sh
set -u
# 每次在容器内用全新目录，state 不落到宿主机，保证复跑结果一致。
mkdir -p /work/fresh /work/state
cp /work/main.tf /work/fresh/main.tf
cd /work/fresh
echo '$ terraform version'
terraform version | head -2
echo '$ terraform init -input=false'
terraform init -input=false -no-color >/tmp/tf-init.log 2>&1
echo "init rc=$?"
echo '$ terraform apply -auto-approve -input=false'
terraform apply -auto-approve -input=false -no-color >/tmp/tf-apply.log 2>&1
echo "apply rc=$?"
echo '$ cat state/gateway.conf'
cat /work/state/gateway.conf
echo '$ printf "timeout=5s\\n" > state/gateway.conf   # 模拟有人在服务器上手改'
printf 'timeout=5s\n' > /work/state/gateway.conf
echo '$ terraform plan -detailed-exitcode -input=false -no-color'
terraform plan -detailed-exitcode -input=false -no-color > /tmp/tf-plan.log 2>&1
plan_rc=$?
sed -n '1,32p' /tmp/tf-plan.log
echo "plan rc=$plan_rc   # 0=无变化 2=有漂移 1=出错"
echo '$ terraform apply -auto-approve -input=false   # 用 IaC 收敛回去'
terraform apply -auto-approve -input=false -no-color >/tmp/tf-fix.log 2>&1
echo "fix apply rc=$?"
echo '$ cat state/gateway.conf'
cat /work/state/gateway.conf
echo '$ terraform plan -detailed-exitcode -input=false -no-color'
terraform plan -detailed-exitcode -input=false -no-color >/tmp/tf-plan-fixed.log 2>&1
echo "plan rc=$?   # 回到 0"

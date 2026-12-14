#!/bin/bash
# 14.2 生产版实验：真实 Terraform 1.9.8，四类 plan 动作 + 漂移 + import + 失败路径 + 可退。
# 全程 local_file + terraform_data，不需要云账号；所有输出为真实回显。
set -u
TF=/root/luban142/terraform/terraform
DIR=/root/luban142/prod
cd "$DIR" || exit 1
export TF_IN_AUTOMATION=1
export TF_INPUT=0

bar() { echo; echo "===== $* ====="; }

rm -f terraform.tfstate terraform.tfstate.backup out-prod.json

bar "1. init：下载钉死版本的 local provider 2.5.2"
"$TF" init -no-color 2>&1 | grep -E 'Installing|Installed|lock file|successfully initialized' | head -10

bar "2. apply 基线：建立 replicas=2 / multi_az=false 的实际态"
"$TF" apply -auto-approve -no-color 2>&1 | grep -E 'Creation complete|Apply complete|Resources:' | head -10
echo "实际文件："; cat out-prod.json; echo

bar "3. ~ update：只改 multi_az 以外的 input，triggers_replace 不动"
cp main.tf /tmp/base.tf
sed 's/replicas = 2/replicas = 3/' main.tf > /tmp/upd.tf && cp /tmp/upd.tf main.tf
"$TF" plan -no-color 2>&1 | grep -E 'will be updated|update in-place|~ input|Plan:' | head -10
cp /tmp/base.tf main.tf

bar "4. -/+ replace：把 multi_az 默认值 false->true（triggers_replace 变化强制重建）"
"$TF" plan -var 'multi_az=true' -no-color 2>&1 | grep -E 'must be replaced|forces replacement|Plan:' | head -8

bar "5. 漂移：手工改真实文件（模拟控制台手改），plan 非空"
echo '{"service":"orders","replicas":99,"image":"orders:HAND-EDIT"}' > out-prod.json
echo "手改后："; cat out-prod.json; echo
"$TF" plan -no-color 2>&1 | grep -E 'local_file.app_config|must be replaced|Plan:' | head -8

bar "6. 漂移纠正：apply 把手改改回代码声明值"
"$TF" apply -auto-approve -no-color 2>&1 | grep -E 'Apply complete|Resources:' | head -5
echo "纠正后："; cat out-prod.json; echo

bar "7. import：删掉 db_instance 的 state 记录，用它的真实 id 重新纳入管理"
DBID=$("$TF" state show terraform_data.db_instance -no-color | grep -E '^ +id' | awk '{print $NF}' | tr -d '"')
echo "资源真实 id：$DBID"
"$TF" state rm terraform_data.db_instance -no-color 2>&1 | head -2
echo "state 里已无该资源："; "$TF" state list -no-color
"$TF" import terraform_data.db_instance "$DBID" -no-color 2>&1 | grep -E 'Importing|Import prepared|Import successful' | head -5
echo "import 后 state 恢复："; "$TF" state list -no-color

bar "8. 失败路径：required_version 钉死，用错版本直接报错"
cp main.tf /tmp/good-main.tf && sed 's/= 1.9.8/= 9.9.9/' main.tf > /tmp/bad-main.tf && cp /tmp/bad-main.tf main.tf
"$TF" plan -no-color 2>&1 | grep -E 'Error:|Unsupported|required_version|does not match' | head -6
cp /tmp/good-main.tf main.tf

bar "9. 可退：destroy 收回全部资源"
"$TF" destroy -auto-approve -no-color 2>&1 | grep -E 'Destroying|Destruction complete|Destroy complete|Resources:' | head -10
ls out-prod.json 2>&1 || echo "out-prod.json 已删除（资源已收回）"

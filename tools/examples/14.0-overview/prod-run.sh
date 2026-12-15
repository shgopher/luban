#!/bin/bash
# 第 14 章概论生产版：远程 Ubuntu 24.04.1 / Terraform 1.9.8 / hashicorp/local 2.5.2。
# 只在本脚本自己创建的 /root/luban-14.0-prod 目录里写文件，不碰其他目录。

PROD_DIR=${PROD_DIR:-/root/luban-14.0-prod}
cd "$PROD_DIR" || exit 99

echo '$ ./terraform version'
./terraform version | head -3

echo '$ ./terraform init -input=false -no-color'
./terraform init -input=false -no-color 2>&1
echo "exit=$?"

echo '$ ./terraform apply -auto-approve -input=false -no-color 2>&1'
./terraform apply -auto-approve -input=false -no-color 2>&1
echo "exit=$?"

echo '$ ./terraform plan -detailed-exitcode -input=false -no-color 2>&1'
./terraform plan -detailed-exitcode -input=false -no-color 2>&1
echo "exit=$?"

echo '$ printf LOG_LEVEL=debug > runtime/app.env   # 模拟有人在控制台手改'
printf 'LOG_LEVEL=debug\nDB_POOL=20\nIMAGE=v1.2.0\n' > runtime/app.env
echo '$ ./terraform plan -detailed-exitcode -input=false -no-color 2>&1'
./terraform plan -detailed-exitcode -input=false -no-color 2>&1
echo "exit=$?"

echo '$ ./terraform apply -auto-approve -input=false -no-color 2>&1   # 回写期望态后收敛'
./terraform apply -auto-approve -input=false -no-color 2>&1
echo "exit=$?"

echo '$ ./terraform plan -detailed-exitcode -input=false -no-color 2>&1'
./terraform plan -detailed-exitcode -input=false -no-color 2>&1
echo "exit=$?"

echo '$ cp desired.tf desired.tf.good; 写入残缺 HCL; ./terraform validate -no-color 2>&1'
cp -f desired.tf desired.tf.good
printf 'resource "local_file" "app_config" {\n  filename = "%s/runtime/app.env"\n  content  = "LOG_LEVEL=info\n' "$PROD_DIR" > desired.tf
./terraform validate -no-color 2>&1
echo "exit=$?"

echo '$ cp desired.tf.good desired.tf; ./terraform validate -no-color 2>&1   # 退回正确配置'
cp -f desired.tf.good desired.tf
./terraform validate -no-color 2>&1
echo "exit=$?"

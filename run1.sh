#!/bin/bash
bash /root/exp1.sh
echo
sed -i '/失败路径 C/,$d' /root/exp2.sh
bash /root/exp2.sh

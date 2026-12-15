#!/bin/bash
# 10.1 生产版的一次性环境准备，在 Ubuntu 24.04.1（root）上执行。
# 只创建目录、安装包、下载二进制、注册 systemd 服务；不删除任何已有内容。
set -e
export DEBIAN_FRONTEND=noninteractive
mkdir -p /opt/luban-10.1/bin /opt/luban-10.1/weed-data /opt/luban-10.1/nfs/export
apt-get install -y -qq nfs-kernel-server
modprobe nfs
modprobe nfsd

cd /opt/luban-10.1
curl --noproxy '*' -fsSL -o weed.tar.gz 'https://github.com/seaweedfs/seaweedfs/releases/download/4.57/linux_amd64.tar.gz'
tar -xzf weed.tar.gz weed
curl --noproxy '*' -fsSL -o bin/mc 'https://github.com/minio/mc/releases/download/RELEASE.2025-08-13T08-35-41Z/mc.linux-amd64.RELEASE.2025-08-13T08-35-41Z'
chmod +x bin/mc

cat > /etc/systemd/system/luban101-weed.service <<'EOF'
[Unit]
Description=Luban 10.1 SeaweedFS S3 gateway
After=network.target
[Service]
Type=simple
WorkingDirectory=/opt/luban-10.1
ExecStart=/opt/luban-10.1/weed server -dir=/opt/luban-10.1/weed-data -s3 -s3.port=8333 -master.port=9333 -volume.port=9340 -filer.port=8888 -ip=127.0.0.1
Restart=on-failure
[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl start luban101-weed

grep -q '/opt/luban-10.1/nfs/export' /etc/exports || \
  echo '/opt/luban-10.1/nfs/export 127.0.0.1(rw,sync,no_subtree_check,no_root_squash)' >> /etc/exports
systemctl start rpcbind nfs-server
exportfs -ra
mkdir -p /mnt/luban101-nfs
mount -t nfs4 127.0.0.1:/opt/luban-10.1/nfs/export /mnt/luban101-nfs

echo 'READY: bash /opt/luban-10.1/run101.sh'

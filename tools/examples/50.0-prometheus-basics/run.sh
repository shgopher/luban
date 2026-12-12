#!/usr/bin/env bash
# 50.0 生产版一键复现（Ubuntu 24.04，root）
# 用法：export GF_PASS=<口令> && sudo bash run.sh        装+起+连+验
#       sudo bash run.sh down                            全部清理并验证
# 对应正文：v2/L4-组件与技术/50-可观测性/50.0-Prometheus上手.md
set -euo pipefail

PROM_VER=3.5.0
GF_VER=13.4.0
PROM_URL="https://github.com/prometheus/prometheus/releases/download/v${PROM_VER}/prometheus-${PROM_VER}.linux-amd64.tar.gz"
GF_URL="https://dl.grafana.com/oss/release/grafana-${GF_VER}.linux-amd64.tar.gz"
HERE="$(cd "$(dirname "$0")" && pwd)"

if [[ "${1:-}" == "down" ]]; then
  echo "== 退：停止并注销三个服务 =="
  systemctl stop demo-target grafana prometheus || true
  systemctl disable demo-target grafana prometheus || true
  echo "== 验证 =="
  systemctl is-active prometheus demo-target grafana || true
  ss -tlnp | grep -E ':(9090|3000|9091)\b' || echo PORTS_CLOSED
  rm -rf /etc/prometheus /var/lib/prometheus /opt/grafana \
    /usr/local/bin/prometheus /usr/local/bin/promtool /usr/local/bin/demo-target \
    /etc/systemd/system/{prometheus,demo-target,grafana}.service
  systemctl daemon-reload
  echo "CLEAN_DONE"
  exit 0
fi

: "${GF_PASS:?请先 export GF_PASS=<你给 Grafana 设的口令>}"

echo "== 装：下载 Prometheus ${PROM_VER} 并校验 sha256 =="
cd /tmp
curl -sLO "$PROM_URL"
curl -sL "https://github.com/prometheus/prometheus/releases/download/v${PROM_VER}/sha256sums.txt" -o sha256sums.txt
grep "linux-amd64.tar.gz" sha256sums.txt | awk '{print $1}' > expected.sha
sha256sum "prometheus-${PROM_VER}.linux-amd64.tar.gz" | awk '{print $1}' > got.sha
cmp expected.sha got.sha && echo SHA256_MATCH

echo "== 落位 =="
tar xzf "prometheus-${PROM_VER}.linux-amd64.tar.gz"
useradd --no-create-home --shell /usr/sbin/nologin prometheus 2>/dev/null || true
mkdir -p /etc/prometheus/rules /var/lib/prometheus
cp "prometheus-${PROM_VER}.linux-amd64/prometheus" "prometheus-${PROM_VER}.linux-amd64/promtool" /usr/local/bin/
chown -R prometheus:prometheus /etc/prometheus /var/lib/prometheus
prometheus --version | head -1

echo "== 连：编译并安装 demo-target（需要 Go） =="
command -v go >/dev/null || apt-get install -y golang-go
cd "$HERE/demo-target"
go build -o /usr/local/bin/demo-target main.go

echo "== 配置 =="
cp "$HERE/configs/prometheus.yml" /etc/prometheus/prometheus.yml
cp "$HERE/configs/rules.yml" /etc/prometheus/rules/rules.yml
cp "$HERE/configs/prometheus.service" /etc/systemd/system/prometheus.service
cp "$HERE/configs/demo-target.service" /etc/systemd/system/demo-target.service
chown -R prometheus:prometheus /etc/prometheus

echo "== 检查（先 check 再 start） =="
promtool check config /etc/prometheus/prometheus.yml

echo "== 起 =="
systemctl daemon-reload
systemctl enable --now prometheus demo-target
sleep 5
systemctl is-active prometheus demo-target
curl -s localhost:9090/-/ready; echo

echo "== Grafana ${GF_VER} =="
cd /tmp
curl -sL -o "grafana-${GF_VER}.linux-amd64.tar.gz" "$GF_URL"
tar xzf "grafana-${GF_VER}.linux-amd64.tar.gz"
mv "grafana-${GF_VER}" /opt/grafana
useradd --no-create-home --shell /usr/sbin/nologin grafana 2>/dev/null || true
cp "$HERE/configs/prometheus-datasource.yml" /opt/grafana/conf/provisioning/datasources/prom.yml
chown -R grafana:grafana /opt/grafana
# 口令经 systemd 环境变量注入，不写进文件
sed "s|Environment=GF_SECURITY_ADMIN_PASSWORD=.*|Environment=GF_SECURITY_ADMIN_PASSWORD=${GF_PASS}|" \
  "$HERE/configs/grafana.service" > /etc/systemd/system/grafana.service
systemctl daemon-reload
systemctl enable --now grafana
echo "等待 Grafana 建库迁表（实测 30~60 秒）..."
for i in $(seq 1 30); do
  curl -s --max-time 2 localhost:3000/api/health >/dev/null 2>&1 && break
  sleep 3
done
curl -s localhost:3000/api/health; echo

echo "== 验：第一条 PromQL =="
sleep 5
promtool query instant http://localhost:9090 up
promtool query instant http://localhost:9090 'demo:requests:rate1m'
echo "浏览器打开 http://<服务器IP>:3000 ，账号 admin，口令为你 export 的 GF_PASS"
echo "ALL_UP"

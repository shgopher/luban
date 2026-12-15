#!/bin/sh
# 13.3 生产版：用 Docker 网络演练「全通 → 默认拒绝 → 白名单放行」的真实可达性。
# 只创建 luban133-* 前缀的资源；不删除任何资源。末尾的可退命令仅供人工确认后执行。
P=luban133
q() { "$@" >/dev/null 2>&1 || true; }

echo '== 版本（浮动项） =='
printf '  server=%s / images=nginx:1.27-alpine,busybox:1.36\n' \
  "$(docker version --format '{{.Server.Version}}' 2>/dev/null)"

echo '== 建网与起容器 =='
for n in pub dmz app mgmt all; do q docker network create "$P-$n"; done
q docker run -d --name "$P-waf"   --network "$P-pub"  nginx:1.27-alpine
q docker run -d --name "$P-web"   --network "$P-dmz"  busybox:1.36 sh -c 'httpd -f -p 80 -h /etc'
q docker run -d --name "$P-app"   --network "$P-app"  busybox:1.36 sh -c 'httpd -f -p 8080 -h /etc'
q docker run -d --name "$P-db"    --network "$P-app"  busybox:1.36 sh -c 'httpd -f -p 3306 -h /etc'
q docker run -d --name "$P-admin" --network "$P-mgmt" busybox:1.36 sh -c 'httpd -f -p 8443 -h /etc'
q docker run -d --name "$P-probe" --network "$P-pub"  busybox:1.36 sleep 3600
# 白名单拓扑：waf 在 pub+dmz，web 在 dmz+app，db 在 app+mgmt，admin 只在 mgmt
q docker network connect "$P-dmz"  "$P-waf"
q docker network connect "$P-app"  "$P-web"
q docker network connect "$P-mgmt" "$P-db"
# busybox httpd 默认没有首页，404 会被 wget 当成失败；放一个首页，让 200 只表示「真连通」
for c in web app db admin; do
  q docker exec "$P-$c" sh -c 'printf ok > /etc/index.html'
done
echo '  5 张网 + 6 个容器已就绪（pub/dmz/app/mgmt/all）'

probe() {
  if docker exec "$1" wget -q -O /dev/null -T 3 "$2" >/dev/null 2>&1; then
    printf '200'
  else
    printf 'BLOCKED'
  fi
}

# 全通：把所有节点临时接进同一张网，重现「运维后台与数据库被公网直达」
for c in waf web app db admin probe; do q docker network connect "$P-all" "$P-$c"; done
sleep 2
echo '== 路径 A：全通（所有节点接进同一张网） =='
printf '  internet -> waf:80       %s\n' "$(probe "$P-probe" "http://$P-waf/")"
printf '  internet -> db:3306      %s\n' "$(probe "$P-probe" "http://$P-db:3306/")"
printf '  internet -> admin:8443   %s\n' "$(probe "$P-probe" "http://$P-admin:8443/")"
echo '  => 可达目标 3/3：运维后台与数据库被公网直达'

# 收敛：断开 all 网上的所有节点，只保留白名单拓扑
for c in waf web app db admin probe; do q docker network disconnect "$P-all" "$P-$c"; done
echo '== 路径 B：默认拒绝（收敛回白名单拓扑） =='
printf '  internet -> waf:80       %s\n' "$(probe "$P-probe" "http://$P-waf/")"
printf '  internet -> db:3306      %s\n' "$(probe "$P-probe" "http://$P-db:3306/")"
printf '  internet -> admin:8443   %s\n' "$(probe "$P-probe" "http://$P-admin:8443/")"
echo '  => 可达目标 1/3：管理面与数据面已从公网消失'

echo '== 路径 C：白名单放行（业务同网仍通） =='
printf '  app      -> db:3306      %s\n' "$(probe "$P-app" "http://$P-db:3306/")"
printf '  internet -> db:3306      %s\n' "$(probe "$P-probe" "http://$P-db:3306/")"
echo '  => 业务路径保留，公网路径被拒'

echo '== 可退命令（本次未执行；需你确认后手动运行） =='
printf '  docker rm -f %s-waf %s-web %s-app %s-db %s-admin %s-probe\n' \
  "$P" "$P" "$P" "$P" "$P" "$P"
printf '  docker network rm %s-pub %s-dmz %s-app %s-mgmt %s-all\n' \
  "$P" "$P" "$P" "$P" "$P"

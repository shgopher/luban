#!/bin/sh
# 6.0 Docker 上手：把这一节能引用的回显，一条命令全跑出来。
# 用法：./run.sh        （需要本机 Docker 可用；会创建并清理 demo60-* 资源）
set -u
cd "$(dirname "$0")"

now() { perl -MTime::HiRes=time -e 'printf "%.2f", time'; }
secs() { awk "BEGIN{printf \"%.2f\", $2-$1}"; }

clean() {
  docker rm -f demo60-svc demo60-svc2 demo60-fat demo60-db demo60-cli demo60-oom demo60-reg >/dev/null 2>&1
  docker volume rm demo60-data >/dev/null 2>&1
  docker network rm demo60-net >/dev/null 2>&1
  rm -f from-container.txt to-container.txt
}
clean

echo "### 0 环境（版本要钉死，回显才对得上）"
docker version --format 'client {{.Client.Version}} / server {{.Server.Version}} / API {{.Server.APIVersion}}'
docker info --format 'storage driver={{.Driver}} arch={{.Architecture}}'
echo

echo "### 1 编译 + 第一次构建（冷，--no-cache 让每一步都真跑）"
VERSION=1.0 ./build.sh
T0=$(now); docker build --no-cache -q -t demo/svc:1.0 . ; T1=$(now)
echo "第一次构建耗时：$(secs "$T0" "$T1")s"
docker images demo/svc:1.0 --format '{{.Repository}}:{{.Tag}}  {{.Size}}'
echo
echo "--- 镜像里有哪些层（从下往上看：越靠下越底层）"
docker history demo/svc:1.0 --format '{{.Size}}\t{{.CreatedBy}}' | cut -c1-72
echo

echo "### 2 改一版，重建：好顺序只有最后一层重建"
# 版本号带上时间，保证二进制真的变了（否则 BuildKit 会命中上一次运行的缓存，看不出效果）
V2="1.1-$(date +%H%M%S)"
VERSION="$V2" ./build.sh >/dev/null
T0=$(now); docker build --progress=plain -t demo/svc:1.1 . 2>&1 | grep -E 'CACHED|\[[0-9]/3\]|DONE [0-9]' ; T1=$(now)
echo "好顺序重建耗时：$(secs "$T0" "$T1")s"
echo

echo "### 3 同样的改动，坏顺序（先拷二进制再装依赖）"
T0=$(now); docker build --no-cache --progress=plain -f Dockerfile.bad -t demo/svc:bad . 2>&1 | grep -E 'apk add|OK: ' ; T1=$(now)
echo "坏顺序第一次构建耗时：$(secs "$T0" "$T1")s"
VERSION="1.2-$(date +%H%M%S)" ./build.sh >/dev/null
T0=$(now); docker build --progress=plain -f Dockerfile.bad -t demo/svc:bad2 . 2>&1 | grep -E 'apk add|OK: |CACHED' ; T1=$(now)
echo "坏顺序改一版后重建耗时：$(secs "$T0" "$T1")s"
VERSION=1.0 ./build.sh >/dev/null
echo

echo "### 4 起容器：-d -p"
docker run -d --name demo60-svc -p 8080:8080 demo/svc:1.0
echo "--- docker ps（只看自己这个）"
docker ps --filter name=demo60-svc --format '{{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}'
echo "--- 端口映射"
docker port demo60-svc
echo "--- 从宿主请求"
curl -s --noproxy '*' http://127.0.0.1:8080/
echo

echo "### 5 logs / exec / cp"
echo "--- docker logs"
docker logs demo60-svc
echo "--- docker logs -t --tail 1（带时间戳）"
docker logs -t --tail 1 demo60-svc
echo "--- docker exec：容器里谁是 PID 1"
docker exec demo60-svc ps -ef
echo "--- docker exec：容器里的系统版本"
docker exec demo60-svc cat /etc/os-release | head -2
echo "--- docker cp：从容器拷出来"
docker cp demo60-svc:/etc/alpine-release ./from-container.txt && cat ./from-container.txt
echo "--- docker cp：拷进去"
echo hello-from-host > ./to-container.txt
docker cp ./to-container.txt demo60-svc:/tmp/
docker exec demo60-svc cat /tmp/to-container.txt
echo "--- docker cp 一个不存在的路径"
docker cp demo60-svc:/nope ./x.txt 2>&1
echo

echo "### 6 可写层：容器里写的东西，删容器就没了"
for i in 1 2 3; do curl -s --noproxy '*' http://127.0.0.1:8080/hits; done
echo "--- docker diff（A=新增，C=改动，D=删除）"
docker diff demo60-svc
echo "--- 删容器、用同一个镜像再起一个"
docker rm -f demo60-svc >/dev/null
docker run -d --name demo60-svc -p 8080:8080 demo/svc:1.0 >/dev/null
sleep 0.6
curl -s --noproxy '*' http://127.0.0.1:8080/hits
echo "--- 可写层有多大：往容器里写 200 MiB"
docker rm -f demo60-svc >/dev/null
docker run -d --name demo60-fat alpine:3.20 sh -c 'dd if=/dev/zero of=/big bs=1M count=200 2>/dev/null; sleep 600' >/dev/null
sleep 2
docker ps -s --filter name=demo60-fat --format '{{.Names}}\t镜像{{.Image}}\t{{.Size}}'
docker rm -f demo60-fat >/dev/null
echo

echo "### 7 卷：换个容器，数据还在"
docker volume create demo60-data
docker run -d --name demo60-svc -p 8080:8080 -v demo60-data:/data demo/svc:1.0 >/dev/null
sleep 0.6
for i in 1 2; do curl -s --noproxy '*' http://127.0.0.1:8080/hits; done
docker rm -f demo60-svc >/dev/null
docker run -d --name demo60-svc -p 8080:8080 -v demo60-data:/data demo/svc:1.0 >/dev/null
sleep 0.6
echo "--- 容器是新的，卷是旧的："
curl -s --noproxy '*' http://127.0.0.1:8080/hits
docker volume inspect demo60-data --format '数据落在：{{.Mountpoint}}'
echo

echo "### 8 网络：默认 bridge 里名字不通，自定义网络里通"
docker run -d --name demo60-db alpine:3.20 sleep 600 >/dev/null
echo "--- 默认 bridge：按名字"
docker run --rm alpine:3.20 ping -c 1 -W 1 demo60-db 2>&1 | head -2
echo "--- 默认 bridge：按 IP"
DIP=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' demo60-db)
echo "demo60-db 的 IP：$DIP"
docker run --rm alpine:3.20 ping -c 1 -W 1 "$DIP" 2>&1 | head -2
echo "--- 自定义网络：按名字"
docker network create demo60-net >/dev/null
docker rm -f demo60-db >/dev/null
docker run -d --name demo60-db --network demo60-net alpine:3.20 sleep 600 >/dev/null
docker run --rm --network demo60-net alpine:3.20 sh -c 'getent hosts demo60-db'
echo

echo "### 9 失败路径（五条，都是线上会遇到的原话）"
echo "--- ① 容器「起来了」又退出：docker ps 里根本看不见它"
docker run -d --name demo60-svc2 -p 8081:8080 demo/svc:1.0 >/dev/null
sleep 0.6
curl -s --noproxy '*' http://127.0.0.1:8081/crash
sleep 0.6
echo "docker ps："; docker ps --filter name=demo60-svc2 --format '{{.Names}}'
echo "docker ps -a："; docker ps -a --filter name=demo60-svc2 --format '{{.Names}}\t{{.Status}}'
echo "docker logs："; docker logs demo60-svc2 2>&1 | tail -2
docker rm -f demo60-svc2 >/dev/null
echo
echo "--- ② 端口被占"
docker run -d --name demo60-svc2 -p 8080:8080 demo/svc:1.0 2>&1 | grep 'docker: Error'
docker ps -a --filter name=demo60-svc2 --format '留下的东西：{{.Names}} {{.Status}}'
docker rm -f demo60-svc2 >/dev/null 2>&1
echo
echo "--- ③ 服务只听 127.0.0.1：容器里能访问，宿主访问不到"
docker run -d --name demo60-local -e BIND=127.0.0.1 -p 8081:8080 demo/svc:1.0 >/dev/null
sleep 0.6
echo "容器内：$(docker exec demo60-local wget -qO- http://127.0.0.1:8080/healthz)"
echo "宿主上："; curl -sS --noproxy '*' http://127.0.0.1:8081/healthz 2>&1 | head -3
docker rm -f demo60-local >/dev/null
echo
echo "--- ④ 内存上限 64 MiB，业务要 200 MiB"
docker run -d --name demo60-oom --memory 64m -p 8082:8080 demo/svc:1.0 >/dev/null
sleep 0.6
echo "容器看到的 memory.max：$(docker exec demo60-oom cat /sys/fs/cgroup/memory.max) 字节"
curl -sS --noproxy '*' --max-time 10 'http://127.0.0.1:8082/leak?mb=200' 2>&1 | head -2
sleep 0.5
docker ps -a --filter name=demo60-oom --format '{{.Names}}\t{{.Status}}'
docker inspect demo60-oom --format 'OOMKilled={{.State.OOMKilled}} ExitCode={{.State.ExitCode}}'
echo "logs 里有什么："; docker logs demo60-oom 2>&1 | tail -2
docker rm -f demo60-oom >/dev/null
echo
echo "--- ⑤ 镜像 tag 打错 / 入口文件不存在"
docker run --rm demo/svc:9.9 2>&1 | head -2
docker run --rm --entrypoint /etc/missing demo/svc:1.0 2>&1 | head -1
echo

echo "### 10 生产上再加三件小事"
echo "--- 健康检查：探对了是 healthy"
docker run -d --name demo60-hc -p 8085:8080 \
  --health-cmd 'wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1' \
  --health-interval=2s --health-retries=2 demo/svc:1.0 >/dev/null
sleep 5
docker ps --filter name=demo60-hc --format '{{.Names}}\t{{.Status}}'
docker rm -f demo60-hc >/dev/null
echo "--- 健康检查：探错了是 unhealthy（探针自己写的端口不对，是常见事故）"
docker run -d --name demo60-hc -p 8085:8080 \
  --health-cmd 'wget -qO- http://127.0.0.1:9999/healthz >/dev/null || exit 1' \
  --health-interval=2s --health-retries=1 demo/svc:1.0 >/dev/null
sleep 6
docker ps --filter name=demo60-hc --format '{{.Names}}\t{{.Status}}'
docker inspect demo60-hc --format '{{json .State.Health}}' | cut -c1-200
echo
docker rm -f demo60-hc >/dev/null
echo
echo "--- 进程崩了自动拉起：--restart=always"
docker run -d --name demo60-ar --restart=always -p 8086:8080 demo/svc:1.0 >/dev/null
sleep 0.6
curl -s --noproxy '*' http://127.0.0.1:8086/crash
sleep 2.5
docker ps --filter name=demo60-ar --format '{{.Names}}\t{{.Status}}'
docker inspect demo60-ar --format 'RestartCount={{.RestartCount}}'
docker logs demo60-ar 2>&1 | tail -3
docker rm -f demo60-ar >/dev/null
echo
echo "--- 加固：只读根 + 非 root + 丢掉所有 capabilities"
echo "先按原样加："
docker run -d --name demo60-hard --read-only -u 10001:10001 -p 8088:8080 demo/svc:1.0 2>&1 | head -1
sleep 1
docker ps -a --filter name=demo60-hard --format '{{.Status}}'
docker logs demo60-hard 2>&1 | tail -1
docker rm -f demo60-hard >/dev/null 2>&1
echo "给 /data 一个可写的 tmpfs 之后："
docker run -d --name demo60-hard --read-only -u 10001:10001 --cap-drop ALL \
  --tmpfs /data:rw,mode=1777 -p 8088:8080 demo/svc:1.0 >/dev/null
sleep 0.8
docker ps --filter name=demo60-hard --format '{{.Status}}'
curl -s --noproxy '*' http://127.0.0.1:8088/hits
docker exec demo60-hard id
docker rm -f demo60-hard >/dev/null
echo
echo "--- 推到仓库、再拉回来（本机起一个 registry）"
docker run -d --name demo60-reg -p 5001:5000 registry:2 >/dev/null
sleep 1.5
docker tag demo/svc:1.0 127.0.0.1:5001/demo/svc:1.0
docker push 127.0.0.1:5001/demo/svc:1.0 2>&1 | tail -2
echo "仓库里现在有："
curl -s --noproxy '*' http://127.0.0.1:5001/v2/demo/svc/tags/list
echo
echo "--- 拉一个不存在的 tag"
docker pull 127.0.0.1:5001/demo/svc:9.9 2>&1 | tail -1
echo

echo "### 11 附：两条只在出错时才会看到的原文"
docker rm -f demo60-x >/dev/null 2>&1
docker run -d --name demo60-x -p 8089:8080 demo/svc:1.0 >/dev/null
sleep 0.5
docker stop demo60-x >/dev/null
echo "--- exec 一个已经停止的容器："
docker exec demo60-x ls 2>&1 | head -1
echo "--- rm 一个还在跑的容器（不加 -f）："
docker start demo60-x >/dev/null
sleep 0.8
docker rm demo60-x 2>&1 | head -1
docker rm -f demo60-x >/dev/null
echo

echo "### 12 收尾：停、删、清"
docker stop demo60-svc
docker rm demo60-svc
echo "--- 删完再查："
docker ps -a --filter name=demo60-svc --format '{{.Names}} {{.Status}}'
echo "（这一行没有输出 = 已经删干净）"
clean
docker rmi demo/svc:bad demo/svc:bad2 demo/svc:1.1 127.0.0.1:5001/demo/svc:1.0 >/dev/null 2>&1
echo "清理完成。demo/svc:1.0 保留着，方便你接着手动敲。"

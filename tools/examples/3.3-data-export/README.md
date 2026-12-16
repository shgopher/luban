# 3.3 数据出境与数据主权：可复跑的原理版与生产版门禁

对应节：[3.3 数据出境与数据主权：数据流地图、判定顺序、证据链](../../v2/需求/3-行业合规与外部约束/3.3-数据出境与数据主权.md)。

## 跑法

```bash
# 原理版：八条固定输入，纯标准库，不依赖网络
cd principle && go vet main.go && go run main.go

# 生产版：先编译二进制，再用两套夹具跑门禁（go run 会把退出码包成 1）
cd ../production
go build -o gate main.go
SHA=1ae0076b6350268a79c6a6446561751a87e5aa26046df3a656feb278dc87f880
./gate -policy policy.json -policy-sha "$SHA" -flows fixtures/good-flows.csv -out good-evidence.json
./gate -policy policy.json -policy-sha "$SHA" -flows fixtures/bad-flows.csv  -out bad-evidence.json   # 期望 exit=1
./gate -policy policy.json -policy-sha 0000000000000000000000000000000000000000000000000000000000000000 -flows fixtures/good-flows.csv -dryrun # 期望 exit=3
```

远程 Ubuntu + 远程 Docker 的完整一键验证：

```bash
scp -r tools/examples/3.3-data-export root@<host>:/root/luban33-20261216/
ssh root@<host> 'bash /root/luban33-20261216/run-remote.sh'
```

## 真实输出与来源

- `raw/local-go1.27.txt`：本机 Go 1.27.1 / darwin，原理版八行 + 生产版三套夹具。
- `raw/remote-all.txt`：远程 Ubuntu 24.04.1 / Go 1.24.5 原生 + Docker 29.10.2 / `alpine:3.20`。
  - 原理版八行与本机逐字一致。
  - 合法夹具 `good_exit=0` / `docker_good_exit=0`，坏夹具 `bad_exit=1` / `docker_bad_exit=1`，三条问题（缺保护措施、路径不符、拆分规避）两端一致。
  - 策略指纹不匹配 `sha_lock_exit=3`（真二进制退出码，不用 `go run`）。
  - 隐性出口沙盘：`luban33-net` 上一个接收容器打印 `RECEIVED path=/ingest body=user_id=u-1001&phone=13800001001&ip=203.0.113.9`；`--network none` 时 `wget: bad address` exit=1。
- 策略指纹 `1ae0076b6350268a79c6a6446561751a87e5aa26046df3a656feb278dc87f880` 来自 `shasum -a 256 policy.json`。改门槛必须改指纹；旧证据文件按版本号留档。
- 门槛来源：国家互联网信息办公室令第 16 号《促进和规范数据跨境流动规定》第 3/5/7/8/9/10/11 条（2024-03-22 施行）；第 20 号令《个人信息出境认证办法》第 5 条（2026-01-01 施行）；2026 年 1 月与 9 月《数据出境安全管理政策法规问答》。具体链接在正文末。

## 浮动说明与边界

- 输出里的文件路径随运行目录变化（`EVIDENCE /root/...` 对 `EVIDENCE /w/...`）；判定行与 `SUMMARY` 在三个环境逐字一致。
- `evidence.json` 的内容稳定（无时间戳），便于对拍；`issues` 顺序固定：逐流问题在前，拆分问题按接收方名排序在后。
- 沙盘只证明「字段能越过边界、门禁能拦住坏清单」。真实接收方法律环境、合同条款、行业目录与监管申报未验证，缺真实业务与法务确认。
- 远程只新建 `/root/luban33-20261216/`、`luban33-net` 与 `--rm` 容器；未删除远程任何既有内容。需要清理时先列清单并确认，再处理自建对象：

```bash
# 仅在用户明确确认后执行；命令只针对本次自建对象
docker stop luban33-receiver 2>/dev/null || true
docker network rm luban33-net 2>/dev/null || true
rm -rf /root/luban33-20261216/
```

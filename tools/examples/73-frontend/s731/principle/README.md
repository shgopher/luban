# s731/principle：不用框架的 CSR / SSR / 流式 SSR

对应 [73.1 前端架构](../../../../../v2/L4-组件与技术/73-前端与客户端架构/73.1-前端架构.md) 的「原理版」与「流式 SSR」两节。只用 Node 内置模块，不装任何依赖。

## server.js：同一份数据，两种渲染

```bash
node server.js
```

```bash
curl -s 127.0.0.1:3000/csr | wc -c              # 360
curl -s 127.0.0.1:3000/ssr | wc -c              # 6701
curl -s 127.0.0.1:3000/api/items | wc -c        # 6703
curl -s 127.0.0.1:3000/csr | grep -c "条目 001" # 0：空壳里没有数据
curl -s 127.0.0.1:3000/ssr | grep -c "条目 001" # 1：服务端拼好的里面有
```

真实环境：Docker 容器 / Debian 12 / Node v22.24.0（2026-12-18）。

## stream.js：流式 SSR

```bash
node stream.js
curl -s -o /dev/null -w 'first_byte=%{time_starttransfer} total=%{time_total}\n' 127.0.0.1:3001/
```

实测连跑三次：

```text
first_byte=0.010348 total=0.810926
first_byte=0.002619 total=0.830667
first_byte=0.003635 total=0.802085
```

首字节 2.6–10.3 ms，总时长 0.80–0.83 s，正好等于脚本里的 `sleep(800)`——**总时长没省，省的是「用户什么时候看见东西」**。

## 会浮动的数

毫秒都跟着机器走（上面是 1 核容器）；字节数（360 / 6701 / 6703）是确定的，除非改 `items` 的条数或字段长度。
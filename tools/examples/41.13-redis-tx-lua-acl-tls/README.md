# 41.13 Redis 事务/Lua/ACL/TLS 示例

对应 [41.13 Redis 事务、Lua、ACL 与 TLS](../../../v2/L4-组件与技术/41-缓存/41.13-Redis事务LuaACL与TLS.md)。

- `setup.sh`：生成自签 CA/服务端/客户端证书，启动 `redis41`（明文 16379，仅测试用）和 `redis41-tls`（`--port 0 --tls-port 6380 --tls-auth-clients yes`，映射 16380）。
- `run_tx_lua_acl.sh` → `raw_tx_lua_acl.txt`：MULTI/EXEC（含运行时错误不回滚）、DISCARD、WATCH 冲突返回 nil、Lua 幂等脚本与库存比较扣减、SCRIPT LOAD/EVALSHA、ACL 用户授权/拒绝/错误密码/未认证。
- `run_tls.sh` → `raw_tls.txt`：明文/无客户端证书/无 CA 校验失败，完整 mTLS 返回 PONG 并读写成功，openssl 查看证书主题与 SAN。
- 镜像：`redis:7.4.2-alpine`。所有 raw 为真实输出。

边界：单机实测，未测 Cluster 多节点 ACL 同步、aclfile 重启加载、主从/Sentinel/Cluster TLS 链路。

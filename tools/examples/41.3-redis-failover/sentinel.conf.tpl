port 26379
protected-mode no
# 监控目标用容器名写，所以要开主机名解析；不 announce-hostnames，让哨兵之间用容器 IP 互相发现。
sentinel resolve-hostnames yes
sentinel monitor mymaster master 6379 2
# 主库多久没响应就判定它挂了（主观下线）。默认值是 30000。
sentinel down-after-milliseconds mymaster __DOWN_AFTER__
# 一次故障转移从发起到放弃的总超时，默认 180000。
sentinel failover-timeout mymaster __FAILOVER_TIMEOUT__
# 选新主之后，同时允许多少个从库去同步新主。1 = 一次一个，避免新主被压垮。
sentinel parallel-syncs mymaster 1

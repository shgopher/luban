# 生产版：MySQL 8.0.46 存储层 fencing

[18.6 脑裂与防护](../../../v2/L1-分布式原理/18-数据复制/18.6-脑裂与防护.md) 的生产版。

```bash
docker run -d --name luban186-mysql-fence -p 13311:3306 \
  -e MYSQL_ROOT_PASSWORD='Luban186Fence!' mysql:8.0.46
MYSQL_PORT=13311 MYSQL_PW='Luban186Fence!' bash run.sh
```

`run.sh` 在 `luban186` 库建 `kv` 与 `epoch_state` 两张演示表，用 `ROW_COUNT()` 记录旧主写被拒还是被收，跑三个场景加一条 epoch 回退失败路径，最后回退演示表到 epoch=1、20 个 key 归零。真实回显见 `raw-prod.txt`（远程 MySQL 8.0.46）。脚本不碰其他库。

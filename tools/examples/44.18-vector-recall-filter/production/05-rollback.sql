-- 可退：本次实验只改会话参数，RESET 立刻回到默认。
-- 按约定不在远程删除任何对象；要删索引/表让读者在自己的环境自行决定。
SET ivfflat.probes=1;
SHOW ivfflat.probes;
RESET ivfflat.probes;
SHOW enable_seqscan;

-- 建错索引时的回滚命令（写在纸上，本次未执行）：
-- DROP INDEX IF EXISTS docs4418_ivf;
-- DROP TABLE IF EXISTS docs4418_l2;

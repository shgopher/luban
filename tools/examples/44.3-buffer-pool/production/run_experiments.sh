#!/bin/bash
P="Luban443Demo"
sql(){ docker exec luban443-mysql mysql -uroot -p$P "$@" 2>/dev/null; }
ready(){ for i in $(seq 1 45); do docker exec luban443-mysql mysqladmin -uroot -p$P ping >/dev/null 2>&1 && return 0; sleep 1; done; return 1; }
snap(){ echo "SNAP|$1|$(sql -N -e "SELECT CONCAT_WS(\",\",POOL_SIZE,FREE_BUFFERS,DATABASE_PAGES,OLD_DATABASE_PAGES,PAGES_MADE_YOUNG,PAGES_NOT_MADE_YOUNG,NUMBER_PAGES_GET,HIT_RATE,YOUNG_MAKE_PER_THOUSAND_GETS,NOT_YOUNG_MAKE_PER_THOUSAND_GETS) FROM information_schema.INNODB_BUFFER_POOL_STATS WHERE POOL_ID=0")"; }
restart(){ docker restart luban443-mysql >/dev/null 2>&1; ready; }
scan(){ sql -N -e "SELECT COUNT(LENGTH(note)) FROM luban443.orders"; }

echo "ENV|$(sql -N -e "SELECT CONCAT_WS(\",\",VERSION(),@@innodb_page_size,@@innodb_buffer_pool_size,@@innodb_old_blocks_pct,@@innodb_old_blocks_time)")"
echo "DATASIZE|$(sql -N -e "SELECT CONCAT(TABLE_ROWS,\"rows,\",ROUND(DATA_LENGTH/1024/1024,1),\"MBdata,\",ROUND(INDEX_LENGTH/1024/1024,1),\"MBidx\") FROM information_schema.TABLES WHERE TABLE_SCHEMA=\"luban443\" AND TABLE_NAME=\"orders\"")"

# ===== SCENE 1: working set size vs hit rate, pool fixed 32MB =====
echo "### SCENE1 working-set-vs-pool ###"
for span in 200 20000 200000; do
  restart
  snap "ws${span}-cold"
  sql -e "CALL luban443.hotread(20000,$span)" >/dev/null 2>&1
  snap "ws${span}-after20000"
done

# ===== SCENE 2: scan pollution + recovery, guard ON vs OFF =====
echo "### SCENE2 scan-pollution-guard ###"
for guard in 1000 0; do
  restart
  sql -e "SET GLOBAL innodb_old_blocks_time=$guard" >/dev/null 2>&1
  snap "g${guard}-cold"
  sql -e "CALL luban443.hotread(20000,200)" >/dev/null 2>&1
  snap "g${guard}-hot"
  echo "SCANRET|g${guard}|$(scan)"
  snap "g${guard}-scanned"
  sql -e "CALL luban443.hotread(20000,200)" >/dev/null 2>&1
  snap "g${guard}-recovered"
done
echo "DONE"

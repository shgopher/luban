#!/bin/bash
P="Luban443Demo"; sql(){ docker exec luban443-mysql mysql -uroot -p$P "$@" 2>&1 | grep -v "Using a password"; }
docker restart luban443-mysql >/dev/null 2>&1; for i in $(seq 1 45); do docker exec luban443-mysql mysqladmin -uroot -p$P ping >/dev/null 2>&1 && break; sleep 1; done
echo "### baseline ###"; sql -N -e "SELECT CONCAT(\"pool=\",@@innodb_buffer_pool_size,\" chunk=\",@@innodb_buffer_pool_chunk_size,\" pct=\",@@innodb_old_blocks_pct,\" time=\",@@innodb_old_blocks_time,\" page=\",@@innodb_page_size)"
echo "### FAIL-1 change page size at runtime ###"; sql -e "SET GLOBAL innodb_page_size=8192"
echo "### FAIL-2 change instances at runtime ###"; sql -e "SET GLOBAL innodb_buffer_pool_instances=2"
echo "### FAIL-3 request 40MB -> aligned ###"; sql -e "SET GLOBAL innodb_buffer_pool_size=41943040"; sql -N -e "SELECT @@innodb_buffer_pool_size"
echo "### RESIZE online grow to 64MB then back ###"; sql -e "SET GLOBAL innodb_buffer_pool_size=67108864"; echo -n "grow=>"; sql -N -e "SELECT @@innodb_buffer_pool_size"; sql -e "SET GLOBAL innodb_buffer_pool_size=33554432"; echo -n "back=>"; sql -N -e "SELECT @@innodb_buffer_pool_size"

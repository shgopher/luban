#!/bin/sh
# 本地列族库实测：docker run -d --name luban4415-cassandra -p 19042:9042 -e MAX_HEAP_SIZE=512M -e HEAP_NEWSIZE=128M docker.m.daocloud.io/library/cassandra:5.0
C=luban4415-cassandra
c0() {
  echo "\$ cqlsh -e '$1'"
  docker exec "$C" cqlsh -e "$1"
  echo
}
c() {
  echo "\$ cqlsh -k luban4415 -e '$1'"
  docker exec "$C" cqlsh -k luban4415 -e "$1"
  echo
}

c0 "CREATE KEYSPACE IF NOT EXISTS luban4415 WITH replication = {'class':'SimpleStrategy','replication_factor':1};"
c "DROP TABLE IF EXISTS orders_by_id; DROP TABLE IF EXISTS orders_by_user;"
c "CREATE TABLE orders_by_id (order_id text PRIMARY KEY, user_id text, item text, ts int);"
c "CREATE TABLE orders_by_user (user_id text, bucket text, ts int, order_id text, item text, PRIMARY KEY ((user_id, bucket), ts, order_id)) WITH CLUSTERING ORDER BY (ts DESC);"
c "INSERT INTO orders_by_id (order_id,user_id,item,ts) VALUES ('o1','u1','i1',1); INSERT INTO orders_by_id (order_id,user_id,item,ts) VALUES ('o2','u1','i2',2); INSERT INTO orders_by_id (order_id,user_id,item,ts) VALUES ('o3','u2','i1',3); INSERT INTO orders_by_id (order_id,user_id,item,ts) VALUES ('o4','u2','i3',4); INSERT INTO orders_by_id (order_id,user_id,item,ts) VALUES ('o5','u3','i2',5); INSERT INTO orders_by_id (order_id,user_id,item,ts) VALUES ('o6','u3','i3',6);"
c "INSERT INTO orders_by_user (user_id,bucket,ts,order_id,item) VALUES ('u1','2026-12',1,'o1','i1'); INSERT INTO orders_by_user (user_id,bucket,ts,order_id,item) VALUES ('u1','2026-12',2,'o2','i2'); INSERT INTO orders_by_user (user_id,bucket,ts,order_id,item) VALUES ('u2','2026-12',3,'o3','i1'); INSERT INTO orders_by_user (user_id,bucket,ts,order_id,item) VALUES ('u2','2026-12',4,'o4','i3'); INSERT INTO orders_by_user (user_id,bucket,ts,order_id,item) VALUES ('u3','2026-12',5,'o5','i2'); INSERT INTO orders_by_user (user_id,bucket,ts,order_id,item) VALUES ('u3','2026-12',6,'o6','i3');"
c "SELECT order_id,item,ts FROM orders_by_id WHERE order_id='o4';"
c "SELECT order_id,item,ts FROM orders_by_user WHERE user_id='u1' AND bucket='2026-12' LIMIT 10;"
c "SELECT order_id,item,ts FROM orders_by_id WHERE user_id='u1';"
c "SELECT order_id,item,ts FROM orders_by_id WHERE user_id='u1' ALLOW FILTERING;"
c "INSERT INTO orders_by_id (order_id,user_id,item,ts) VALUES ('o4','u2','i3',4) IF NOT EXISTS;"
c "DROP TABLE orders_by_id;"
c "DESCRIBE TABLES;"

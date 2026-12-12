#!/bin/sh
# 本地图库实测：docker run -d --name luban4415-neo4j -p 17474:7474 -p 17687:7687 -e NEO4J_AUTH=neo4j/luban4415 -e NEO4J_server_memory_heap_initial__size=256m -e NEO4J_server_memory_heap_max__size=256m -e NEO4J_server_memory_pagecache_size=128m docker.m.daocloud.io/library/neo4j:5.26-community
C=luban4415-neo4j
q() {
  echo "\$ cypher-shell '$1'"
  docker exec "$C" cypher-shell -u neo4j -p luban4415 "$1"
  echo
}

q 'MATCH (n) DETACH DELETE n;'
q "MERGE (i1:Item {name:'i1'}) MERGE (i2:Item {name:'i2'}) MERGE (i3:Item {name:'i3'}) MERGE (u1:Person {name:'u1'}) MERGE (u2:Person {name:'u2'}) MERGE (u3:Person {name:'u3'}) MERGE (u1)-[:BOUGHT]->(i1) MERGE (u1)-[:BOUGHT]->(i2) MERGE (u2)-[:BOUGHT]->(i1) MERGE (u2)-[:BOUGHT]->(i3) MERGE (u3)-[:BOUGHT]->(i2) MERGE (u3)-[:BOUGHT]->(i3) RETURN count(*) AS clauses;"
q "MATCH (n) RETURN labels(n)[0] AS kind, count(*) AS nodes ORDER BY kind;"
q "MATCH ()-[r:BOUGHT]->() RETURN count(r) AS edges;"
q "MATCH (i:Item {name:'i1'})-[r:BOUGHT*1..2]-(other) RETURN DISTINCT other.name AS name ORDER BY name;"
q "PROFILE MATCH (p:Person {name:'u1'}) RETURN p.name AS name;"
q "CREATE INDEX person_name IF NOT EXISTS FOR (p:Person) ON (p.name);"
q "CALL db.awaitIndexes();"
q "PROFILE MATCH (p:Person {name:'u1'}) RETURN p.name AS name;"
q "MATCH (p:Person {nmae:'u1'}) RETURN p.name AS name;"
q "DROP INDEX person_name;"
q "MATCH (n) DETACH DELETE n;"
q "MATCH (n) RETURN count(n) AS nodes;"

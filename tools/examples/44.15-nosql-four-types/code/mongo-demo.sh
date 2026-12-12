#!/bin/sh
# 本地文档库实测：docker run -d --name luban4415-mongo -p 17017:27017 docker.m.daocloud.io/library/mongo:8.0
C=luban4415-mongo
m() {
  echo "\$ mongosh --quiet --eval '$1'"
  docker exec "$C" mongosh --quiet --eval "$1"
  echo
}

m 'db.orders.drop(); db.users.drop(); "dropped"'
m 'db.orders.insertMany([{_id:"o1",user:"u1",item:"i1",ts:1},{_id:"o2",user:"u1",item:"i2",ts:2},{_id:"o3",user:"u2",item:"i1",ts:3},{_id:"o4",user:"u2",item:"i3",ts:4},{_id:"o5",user:"u3",item:"i2",ts:5},{_id:"o6",user:"u3",item:"i3",ts:6}]).acknowledged'
m 'printjson(db.orders.findOne({_id:"o4"}))'
m 'printjson(db.orders.find({user:"u1"}).sort({ts:-1}).limit(2).toArray())'
m 'var e=db.orders.find({user:"u1"}).explain("executionStats").executionStats; printjson({stage:e.executionStages.stage,docs:e.totalDocsExamined,keys:e.totalKeysExamined})'
m 'db.orders.createIndex({user:1})'
m 'var e=db.orders.find({user:"u1"}).explain("executionStats").executionStats; printjson({stage:e.executionStages.stage,inner:e.executionStages.inputStage.stage,docs:e.totalDocsExamined,keys:e.totalKeysExamined})'
m 'db.orders.dropIndex("user_1")'
m 'db.users.insertOne({_id:"u1",name:"阿兰",orders:["i1","i2"]}).acknowledged'
m 'print("avg bytes before=" + db.users.stats().avgObjSize)'
m 'db.users.updateOne({_id:"u1"},{$push:{orders:"i3"}}).modifiedCount'
m 'print("avg bytes after=" + db.users.stats().avgObjSize)'
m 'db.orders.insertOne({_id:"o4",user:"u2",item:"i3"})'
m 'db.users.updateOne({_id:"u1"},{$pull:{orders:"i3"}}).modifiedCount'
m 'print("avg bytes rollback=" + db.users.stats().avgObjSize)'
m 'print("orders=" + db.orders.countDocuments())'

// MongoDB 8.0.40 单成员副本集（有 oplog）；因果会话真实回显
URI = "mongodb://127.0.0.1:27017/?directConnection=true";
conn = new Mongo(URI);
db = conn.getDB("luban164");
const posts = db.posts;
posts.deleteMany({});

function ots(s){ const ot=s.getOperationTime(); return ot ? (ot.t + "/" + ot.i) : "none"; }

// A 因果会话：写帖子 P，写后读（读己之写）
const sA = conn.startSession({causalConsistency:true});
const dA = sA.getDatabase("luban164");
dA.posts.insertOne({_id:"P", title:"帖子P", v:1});
const otA = ots(sA);
const ra = dA.posts.find({_id:"P"}).toArray()[0];
print("A 因果会话写后读: " + JSON.stringify(ra) + " operationTime=" + otA);

// B 写跟随读：会话内先读 P，再写评论 C（replyTo=P），令牌推进
const rp = dA.posts.find({_id:"P"}).toArray()[0];
dA.posts.insertOne({_id:"C", type:"comment", replyTo:rp._id, title:"评论C", v:1});
const otB = ots(sA);
const rb = dA.posts.find({_id:"C"}).toArray()[0];
print("B 写跟随读: " + JSON.stringify(rb) + " operationTime=" + otB);
print("C 令牌推进: " + otA + " -> " + otB);

// D2 失败路径2：重复主键 -> 真实 11000（用仍存活的因果会话）
try { dA.posts.insertOne({_id:"P", title:"重复写", v:2}); print("D2 未报错"); }
catch(e){ print("D2 重复_id err=" + String(e).slice(0,110)); }

// D1 失败路径1：结束的会话再用 -> 真实报错
sA.endSession();
try { dA.posts.find({_id:"P"}).toArray(); print("D1 未报错"); }
catch(e){ print("D1 结束会话再用 err=" + String(e).slice(0,110)); }

// 可退：删除测试数据
const n = posts.deleteMany({_id:{$in:["P","C"]}}).deletedCount;
print("ROLLBACK 删除测试数据 " + n + " 条");

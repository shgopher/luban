// 复算灰度表：同一个 uid 用 sha256(uid) 分 100 桶，<50 走 v1
// 运行：node tests/bucket.js
const crypto = require('node:crypto');

const bucketOf = uid =>
  parseInt(crypto.createHash('sha256').update(uid).digest('hex').slice(0, 8), 16) % 100;
const pick = (uid, random = false) => {
  const b = random ? Math.floor(Math.random() * 100) : bucketOf(uid);
  return b < 50 ? 'v1' : 'v2';
};

function run(label, n, uid, random) {
  let v1 = 0, v2 = 0, switches = 0, prev = null;
  for (let i = 0; i < n; i++) {
    const v = pick(uid, random);
    if (v === 'v1') v1++; else v2++;
    if (prev !== null && v !== prev) switches++;
    prev = v;
  }
  console.log(`${label}: v1=${v1} v2=${v2} 相邻两次换版本=${switches}/${n - 1}`);
}

let n1 = 0, n2 = 0;
for (let i = 1; i <= 1000; i++) (pick('new-user-' + i) === 'v1' ? n1++ : n2++);
console.log(`1000 个新用户（new-user-1..1000）: v1=${n1} v2=${n2}`);

const UID = 's735-user';
console.log(`uid=${UID} sha256 前 8 位 = ${crypto.createHash('sha256').update(UID).digest('hex').slice(0, 8)} bucket=${bucketOf(UID)}`);
run('同一 uid ×1000（cookie 哈希）', 1000, UID, false);
run('同一 uid ×20（随机模式）', 20, UID, true);
run('同一 uid ×20（cookie 哈希）', 20, UID, false);
run('同一 uid ×1000（随机模式）', 1000, UID, true);
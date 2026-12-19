// 前端（JS）侧的精度：安全的整数上限是 2^53-1，超过后静默变成相邻的可表示值。
// 为什么这里用 JS 而不是 Go：精度丢失发生在浏览器的 number 上，Go 的 int64 不丢；
// 用 Go 演示看不到这个现象。运行：node precision.mjs
console.log('Number.MAX_SAFE_INTEGER       =', Number.MAX_SAFE_INTEGER);
console.log('Number.MAX_SAFE_INTEGER + 2   =', Number.MAX_SAFE_INTEGER + 2);
console.log('9007199254740993 === 9007199254740992 ?', 9007199254740993 === 9007199254740992);

const parsed = JSON.parse('{"id":9007199254740993}');
console.log('JSON.parse id                 =', parsed.id);
console.log('parsed.id === 9007199254740993 ?', parsed.id === 9007199254740993);

const snowflake = JSON.parse('{"id":1234567890123456789}');
console.log('雪花 ID 解析后                =', snowflake.id);

console.log('BigInt(parsed.id)             =', BigInt(parsed.id).toString());
try {
  JSON.stringify({ id: 1n });
} catch (e) {
  console.log('JSON.stringify({id:1n})       =', `${e.constructor.name}: ${e.message}`);
}
// 9.6 边缘函数（生产版）：鉴权 + 灰度分流 + URL 重写 + 直接响应
// 跑在 nginx njs 0.8.10 里；对应正文「边缘函数」模型：请求/响应钩子，毫秒级、无状态。
var crypto = require('crypto');
var SECRET = 'luban96-demo-key';

function hmac(uid) {
    return crypto.createHmac('sha256', SECRET).update(uid).digest('hex');
}

// js_content 入口：一次请求只做「判定」，重活回源
function handle(r) {
    var uid = r.args.uid || '';
    var tok = r.headersIn['X-Token'] || '';
    var uri = r.uri;

    if (uri === '/health') {
        r.return(200, 'EDGE-OK\n');
        return;
    }

    if (uri === '/buy') {
        // 1) 鉴权：签名不对，边缘直接拒，不回源（省中心计算）
        if (uid === '' || tok !== hmac(uid)) {
            r.return(401, 'EDGE-DENY bad signature uid=' + uid + '\n');
            return;
        }
        // 2) 灰度分流：uid 末位是偶数 → 走新路径，边缘直接应答
        var last = uid.slice(-1);
        if (parseInt(last) % 2 === 0) {
            r.return(200, 'EDGE-GRAY uid=' + uid + ' (no origin)\n');
            return;
        }
        // 3) 其余回源
        r.internalRedirect('/origin-buy?uid=' + encodeURIComponent(uid));
        return;
    }

    r.return(404, 'EDGE-404 uri=' + uri + '\n');
}

export default { handle };

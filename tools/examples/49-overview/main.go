// 49 概论 · 原理版：一次请求要过的五关，全在一个文件里。
// 只用标准库：go run . 就能跑，不需要 Keycloak、不需要数据库。
// 这里用 HMAC（对称签名）是为了不引入密钥分发；生产版用非对称签名，见 rs/。
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

var key = []byte("demo-key-not-for-prod") // 签发方和验证方共用一把钥匙

// claim 是令牌里携带的声明：谁（Sub）、他还算哪个版本（Ver）、能给什么权限（Perms）、何时过期（Exp）。
type claim struct {
	Sub   string   `json:"sub"`
	Name  string   `json:"name"`
	Ver   int      `json:"ver"`  // 账号版本号：改密码、换角色时 +1
	Perms []string `json:"perms"` // 令牌自带的权限（快照，签发那一刻的）
	Exp   int64    `json:"exp"`   // 过期时间（Unix 秒）
	Jti   string   `json:"jti"`   // 令牌 ID：撤销时记这一条
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func sign(c claim) string {
	body, _ := json.Marshal(c)
	mac := hmac.New(sha256.New, key)
	mac.Write(body)
	return b64(body) + "." + b64(mac.Sum(nil))
}

// parse 只做第 1 关：签名对不对。不判断过期，也不判断这个人还在不在职。
func parse(tok string) (claim, bool) {
	parts := strings.Split(tok, ".")
	if len(parts) != 2 {
		return claim{}, false
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return claim{}, false
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return claim{}, false
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(body)
	if !hmac.Equal(mac.Sum(nil), sig) {
		return claim{}, false
	}
	var c claim
	if json.Unmarshal(body, &c) != nil {
		return claim{}, false
	}
	return c, true
}

// 权威源：真实系统里是 HR 系统或用户表。这里用内存 map 代替。
var directory = map[string]struct {
	active bool
	ver    int
}{
	"u-1001": {active: true, ver: 3}, // alice 在职，账号版本 3
}

// 撤销表：服务端记得"这个令牌已经被踢下线"。
var revoked = map[string]bool{}

var now = time.Now

// gates 依次过五关，返回放行结果和第几关拦下的原因。
func gates(tok, need string) (ok bool, gate int, why string) {
	c, good := parse(tok)
	if !good {
		return false, 1, "签名不对：内容被改过，或者不是我们签的"
	}
	if now().Unix() >= c.Exp {
		return false, 2, "过期了：exp 已经过了"
	}
	sub, found := directory[c.Sub] // 第 3 关：问权威源"他还在吗、版本对不对"
	if !found || !sub.active {
		return false, 3, "权威源查不到，或者已停用"
	}
	if sub.ver != c.Ver {
		return false, 3, "账号版本对不上：改密/停用之后，旧令牌作废"
	}
	allowed := false
	for _, p := range c.Perms {
		if p == need {
			allowed = true
		}
	}
	if !allowed {
		return false, 4, "策略不允许：令牌里没有 " + need
	}
	if revoked[c.Jti] { // 第 5 关：撤销表
		return false, 5, "已被撤销：服务端记录了这个 jti"
	}
	return true, 0, "放行"
}

func main() {
	base := claim{Sub: "u-1001", Name: "alice", Ver: 3,
		Perms: []string{"order:read"}, Exp: now().Add(time.Hour).Unix(), Jti: "jti-1"}
	tok := sign(base)

	// 场景 2：有人把 payload 里的名字改了一个字节
	parts := strings.Split(tok, ".")
	tampered := b64([]byte(`{"sub":"u-1001","name":"mallory","ver":3,"perms":["order:read"]}`)) + "." + parts[1]

	// 场景 3：签发时就已过期
	expired := sign(claim{Sub: "u-1001", Ver: 3, Perms: []string{"order:read"},
		Exp: now().Add(-time.Minute).Unix(), Jti: "jti-2"})

	// 场景 4：账号被停用（权威源改了，令牌没变）
	directory["u-1001"] = struct {
		active bool
		ver    int
	}{active: false, ver: 3}

	// 场景 5：权限不够
	needWrite := base
	needWrite.Jti = "jti-3"

	// 场景 6：被踢下线（撤销表里加一条；另签一个 jti，避免影响场景 1）
	directory["u-1001"] = struct {
		active bool
		ver    int
	}{active: true, ver: 3}
	kicked := base
	kicked.Jti = "jti-4"
	revoked["jti-4"] = true

	type tc struct {
		name string
		tok  string
		need string
	}
	cases := []tc{
		{"① 正常请求", tok, "order:read"},
		{"② 改了 payload 一个字节", tampered, "order:read"},
		{"③ 令牌已过期", expired, "order:read"},
		{"④ 账号已停用", tok, "order:read"},
		{"⑤ 请求 order:write", sign(needWrite), "order:write"},
		{"⑥ 已撤销（踢下线）", sign(kicked), "order:read"},
	}

	fmt.Printf("%-22s %-6s %-4s %s\n", "场景", "结果", "关", "原因")
	for _, c := range cases {
		// 场景 ④ 要把停用状态临时放回去
		if c.name == "④ 账号已停用" {
			directory["u-1001"] = struct {
				active bool
				ver    int
			}{active: false, ver: 3}
		}
		ok, gate, why := gates(c.tok, c.need)
		status := "200"
		if !ok {
			status = "401"
			if gate == 4 {
				status = "403" // 身份没问题，是权限不够
			}
		}
		mark := "-"
		if gate != 0 {
			mark = fmt.Sprintf("%d", gate)
		}
		fmt.Printf("%-22s %-6s %-4s %s\n", c.name, status, mark, why)
		if c.name == "④ 账号已停用" {
			directory["u-1001"] = struct {
				active bool
				ver    int
			}{active: true, ver: 3}
		}
	}

	// 第 1、2 关是纯本地计算；第 3、5 关要问外部存储，代价完全不同。
	n := 100000
	start := time.Now()
	for i := 0; i < n; i++ {
		parse(tok)
	}
	per := time.Since(start) / time.Duration(n)
	fmt.Printf("\n第1关（验签）单次：%v；连跑 %d 次共 %v\n", per, n, time.Since(start).Round(time.Millisecond))
}

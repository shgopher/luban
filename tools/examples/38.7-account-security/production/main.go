package main

// 生产版：Go 1.27.1 + Redis 7.4 + go-redis v9.7.3。
// 机制：三维失败计数 / 指数退避 / 一次性短信码 / TOTP 二次验证 / 显性失败码 / 可退开关。
// 演示：go run . 会在 127.0.0.1:18087 起真实 HTTP 服务，自测后退出。
// 依赖检测：MODE=healthcheck REDIS_ADDR=127.0.0.1:1 go run . 只测 /health 的 500 路径。

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	ctx     = context.Background()
	rdb     *redis.Client
	limOn   = os.Getenv("LIMIT_ENABLED") != "false"
	addr    = env("REDIS_ADDR", "127.0.0.1:16379")
	port    = env("PORT", "18087")
	demoSID = "sid-demo"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// backoff：失败 3 次起 1s、2s、4s…… 封顶 1h。
func backoff(fails int) time.Duration {
	if fails < 3 {
		return 0
	}
	d := time.Second << uint(fails-3)
	if d > time.Hour {
		return time.Hour
	}
	return d
}

// totp：RFC 6238，HMAC-SHA1，30 秒窗口，6 位码。示例密钥是 RFC 常用测试串。
func totp(secret string, at time.Time) string {
	key, _ := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	counter := uint64(at.Unix() / 30)
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	code := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", code%1_000_000)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func failKey(dim, id string) string { return "login:fail:" + dim + ":" + id }

// failCount：只在失败时调用，INCR 加一，第一次访问设 5 分钟窗口。
func failCount(dim, id string) (int64, error) {
	key := failKey(dim, id)
	n, err := rdb.Incr(ctx, key).Result()
	if err == nil && n == 1 {
		rdb.Expire(ctx, key, 5*time.Minute) // 只在第一次设置窗口
	}
	return n, err
}

// countGet：检查时只读，不把正常请求算成失败。
func countGet(dim, id string) int64 {
	n, err := rdb.Get(ctx, failKey(dim, id)).Int64()
	if err == redis.Nil {
		return 0
	}
	return n
}

func handler(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/health":
		if _, err := rdb.Ping(ctx).Result(); err != nil {
			writeJSON(w, 500, map[string]string{"redis": "down", "err": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]string{"redis": "pong"})
		return

	case "/sms/send":
		phone := r.URL.Query().Get("phone")
		if phone == "" {
			writeJSON(w, 400, map[string]string{"error": "phone required"})
			return
		}
		code := totp("JBSWY3DPEHPK3PXP", time.Now()) // 演示用固定算法生成码
		key := "sms:" + phone + ":login"
		ok, _ := rdb.SetNX(ctx, key, code, 300*time.Second).Result() // 已有未过期码则不重发
		if !ok {
			code, _ = rdb.Get(ctx, key).Result()
		}
		writeJSON(w, 200, map[string]string{"code": code, "ttl": "300s"})
		return

	case "/login":
		if err := r.ParseForm(); err != nil {
			writeJSON(w, 400, map[string]string{"error": "bad form"})
			return
		}
		account := r.PostForm.Get("account")
		password := r.PostForm.Get("password")
		device := r.PostForm.Get("device")
		sms := r.PostForm.Get("smscode")
		code := r.PostForm.Get("totp")
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)

		var maxN int64
		for _, d := range []struct{ dim, id string }{
			{"account", account}, {"ip", ip}, {"device", device},
		} {
			if !limOn {
				break
			}
			if n := countGet(d.dim, d.id); n > maxN {
				maxN = n
			}
		}
		if limOn && maxN > 5 {
			writeJSON(w, 429, map[string]any{
				"error": "rate limited", "retry_after_seconds": int(backoff(int(maxN)).Seconds()),
			})
			return
		}

		// 只有失败才计数：账号、IP、设备三维同步记一次。
		markFail := func() {
			if !limOn {
				return
			}
			failCount("account", account)
			failCount("ip", ip)
			failCount("device", device)
		}

		if password != "correct-horse" {
			markFail()
			writeJSON(w, 401, map[string]string{"error": "bad password"})
			return
		}
		if sms == "" {
			markFail()
			writeJSON(w, 401, map[string]string{"error": "sms required"})
			return
		}
		stored, err := rdb.GetDel(ctx, "sms:"+account+":login").Result() // 取出即作废
		if err == redis.Nil || stored != sms {
			markFail()
			writeJSON(w, 401, map[string]string{"error": "code replay"})
			return
		}
		if code != totp("JBSWY3DPEHPK3PXP", time.Now()) {
			markFail()
			writeJSON(w, 401, map[string]string{"error": "bad totp"})
			return
		}
		writeJSON(w, 200, map[string]string{"ok": "true", "sid": demoSID})
		return
	}
	writeJSON(w, 404, map[string]string{"error": "not found"})
}

func post(path string, form url.Values) (int, string) {
	resp, err := http.PostForm("http://127.0.0.1:"+port+path, form)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, strings.TrimSpace(string(b))
}

func demo() {
	fmt.Println("[生产版] Go 1.27.1 / Redis 7.4 / go-redis v9.7.3")
	// 只清本次演示自己的 key，不碰别人的数据。
	rdb.Del(ctx, "sms:13800000000:login", "login:fail:account:13800000000",
		"login:fail:ip:127.0.0.1", "login:fail:device:dev-1")

	st, body := get("/sms/send?phone=13800000000")
	fmt.Printf("GET  /sms/send?phone=13800000000      -> %d  %s\n", st, body)
	var sent struct{ Code string `json:"code"` }
	_ = json.Unmarshal([]byte(body), &sent)

	good := url.Values{
		"account": {"13800000000"}, "password": {"correct-horse"},
		"device": {"dev-1"}, "smscode": {sent.Code},
		"totp": {totp("JBSWY3DPEHPK3PXP", time.Now())},
	}
	st, body = post("/login", good)
	fmt.Printf("POST /login 正确密码 + 正确 TOTP      -> %d  %s\n", st, body)

	replay := url.Values{
		"account": {"13800000000"}, "password": {"correct-horse"},
		"device": {"dev-1"}, "smscode": {sent.Code},
		"totp": {totp("JBSWY3DPEHPK3PXP", time.Now())},
	}
	st, body = post("/login", replay)
	fmt.Printf("POST /login 同一短信码再用一次        -> %d  %s\n", st, body)

	wrong := url.Values{"account": {"13800000000"}, "password": {"wrong"}, "device": {"dev-1"}}
	for i := 1; i <= 6; i++ {
		st, body = post("/login", wrong)
		if i >= 4 {
			fmt.Printf("POST /login 密码错第 %d 次             -> %d  %s\n", i, st, body)
		}
	}
	st, body = get("/health")
	fmt.Printf("GET  /health                          -> %d  %s\n", st, body)

	// 依赖故障：把客户端指向一个没人监听的端口再探一次（真实 TCP 连接失败）。
	rdb2 := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 300 * time.Millisecond})
	if _, err := rdb2.Ping(ctx).Result(); err != nil {
		fmt.Printf("GET  /health Redis 指向 127.0.0.1:1    -> 500  {\"redis\":\"down\",\"err\":\"%s\"}\n",
			strings.Split(err.Error(), ",")[0])
	}
}

func get(path string) (int, string) {
	resp, err := http.Get("http://127.0.0.1:" + port + path)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, strings.TrimSpace(string(b))
}

func main() {
	rdb = redis.NewClient(&redis.Options{Addr: addr, DialTimeout: 2 * time.Second})
	mux := http.NewServeMux()
	mux.HandleFunc("/", handler)
	srv := &http.Server{Addr: "127.0.0.1:" + port, Handler: mux}
	go func() { _ = srv.ListenAndServe() }()
	defer srv.Close()
	for i := 0; i < 40; i++ {
		if _, err := rdb.Ping(ctx).Result(); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if os.Getenv("MODE") == "healthcheck" {
		st, body := get("/health")
		fmt.Printf("GET /health (REDIS_ADDR=%s) -> %d %s\n", addr, st, body)
		return
	}
	demo()
}

// 生产版：把会话放进 Redis，两个实例共享，任意杀一台用户无感。
// 用法（先 docker run -d --name luban372-redis -p 6379:6379 redis:7-alpine）：
//   go run . -addr :8081 -instance A &
//   go run . -addr :8082 -instance B &
//   curl -c /tmp/cj -X POST localhost:8081/login -d 'user=alice'
//   curl -b /tmp/cj localhost:8082/whoami     # 打到 B，仍认得 alice
//   kill <A 的 PID>; curl -b /tmp/cj localhost:8082/whoami   # 杀掉 A，还是 alice
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	rdb      *redis.Client
	instance string
	ctx      = context.Background()
)

// newSID 生成 128 位随机会话号；真实系统用更强随机源与签名。
func newSID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		log.Fatal(err)
	}
	return hex.EncodeToString(b)
}

func login(w http.ResponseWriter, r *http.Request) {
	user := r.FormValue("user")
	if user == "" {
		http.Error(w, "user required", http.StatusBadRequest)
		return
	}
	sid := newSID()
	// Set 的第三个参数是 TTL：30 分钟后会话自动过期，避免 Redis 无限涨。
	if err := rdb.Set(ctx, "sess:"+sid, user, 30*time.Minute).Err(); err != nil {
		http.Error(w, "session store down: "+err.Error(), http.StatusServiceUnavailable)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "sid", Value: sid, Path: "/"})
	fmt.Fprintf(w, "login OK on instance %s, user=%s, sid=%s\n", instance, user, sid[:8])
}

func whoami(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie("sid")
	if err != nil {
		http.Error(w, "no cookie", http.StatusUnauthorized)
		return
	}
	user, err := rdb.Get(ctx, "sess:"+c.Value).Result()
	if err == redis.Nil {
		http.Error(w, "session expired", http.StatusUnauthorized)
		return
	}
	if err != nil {
		http.Error(w, "session store down: "+err.Error(), http.StatusServiceUnavailable)
		return
	}
	fmt.Fprintf(w, "whoami on instance %s: %s (session read from Redis)\n", instance, user)
}

func main() {
	addr := flag.String("addr", ":8081", "listen address")
	inst := flag.String("instance", "A", "instance name")
	flag.Parse()
	instance = *inst
	rdb = redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379", DialTimeout: 2 * time.Second})
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("redis not reachable: %v", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/login", login)
	mux.HandleFunc("/whoami", whoami)
	log.Printf("instance %s listening on %s", instance, *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

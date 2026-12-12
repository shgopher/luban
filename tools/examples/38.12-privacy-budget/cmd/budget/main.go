package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// 原子脚本：先检查余额，再扣预算。两步放在 Redis 里一次执行，
// 避免两个请求同时读到「还剩 0.9」而各自放行。
var spend = redis.NewScript(`
local current = tonumber(redis.call("GET", KEYS[1]) or "0")
local cost = tonumber(ARGV[1])
local limit = tonumber(ARGV[2])
if current + cost > limit then
  return {0, tostring(current), tostring(limit)}
end
redis.call("INCRBYFLOAT", KEYS[1], cost)
return {1, tostring(current + cost), tostring(limit)}
`)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{
		Addr:     env("REDIS_ADDR", "127.0.0.1:56379"),
		Password: env("REDIS_PASSWORD", ""),
		DB:       0,
	})
	// 故意 fail closed：账本不可用就不启动，绝不用「没记账的真值」回答问题。
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("redis 不可用，拒绝启动：%v", err)
	}

	limit, err := strconv.ParseFloat(env("BUDGET_LIMIT", "1.0"), 64)
	if err != nil {
		log.Fatalf("BUDGET_LIMIT 不是数字：%v", err)
	}
	truth, err := strconv.ParseFloat(env("TRUTH", "3000"), 64)
	if err != nil {
		log.Fatalf("TRUTH 不是数字：%v", err)
	}
	listen := env("LISTEN", "127.0.0.1:58080")

	http.HandleFunc("/count", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		group := r.URL.Query().Get("group")
		if group == "" {
			write(w, http.StatusBadRequest, map[string]any{"error": "missing_group"})
			return
		}
		eps, err := strconv.ParseFloat(r.URL.Query().Get("eps"), 64)
		if err != nil || eps <= 0 || eps > 1 {
			write(w, http.StatusBadRequest, map[string]any{"error": "eps_must_be_in_(0,1]"})
			return
		}

		key := "privacy:budget:" + group
		raw, err := spend.Run(ctx, rdb, []string{key}, eps, limit).Result()
		if err != nil {
			write(w, http.StatusServiceUnavailable, map[string]any{"error": "ledger_unavailable", "detail": err.Error()})
			return
		}
		row := raw.([]interface{})
		allowed := row[0].(int64) == 1
		spent, _ := strconv.ParseFloat(row[1].(string), 64)
		if !allowed {
			write(w, http.StatusForbidden, map[string]any{
				"error": "budget_exhausted", "group": group,
				"spent": fmt.Sprintf("%.2f", spent), "limit": fmt.Sprintf("%.2f", limit),
			})
			return
		}

		b := 1 / eps // 计数查询 Δ=1
		rng := rand.New(rand.NewSource(time.Now().UnixNano()))
		u := rng.Float64() - 0.5
		noise := -b * math.Copysign(math.Log(1-2*math.Abs(u)), u)
		write(w, http.StatusOK, map[string]any{
			"group": group, "answer": math.Round(truth+noise),
			"eps": eps, "spent": fmt.Sprintf("%.2f", spent), "limit": fmt.Sprintf("%.2f", limit),
		})
	})

	log.Printf("listening on %s；预算上限 ε=%.1f，账本键 privacy:budget:<group>", listen, limit)
	log.Fatal(http.ListenAndServe(listen, nil))
}

func write(w http.ResponseWriter, code int, body map[string]any) {
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

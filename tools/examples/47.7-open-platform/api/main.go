package main

// 开放平台侧的最小 API：Bearer 令牌 -> introspection 校验 -> 幂等建单。
// 每个请求进来都真的去 Keycloak 问一次“这个令牌还有效吗”，所以“撤销”能立刻生效；
// 代价是每请求一次内网调用，正文里讲了什么时候该缓存、缓存多久。

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
)

var (
	kcBase     = env("KC_BASE", "http://127.0.0.1:8080")
	realm      = env("KC_REALM", "openapi")
	listenAddr = env("LISTEN", ":8082")
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

type order struct {
	ID     string `json:"id"`
	Amount int    `json:"amount"`
	Status string `json:"status"`
}

var (
	mu      sync.Mutex
	orders  = map[string]order{}
	idem    = map[string]string{} // 幂等键 -> 订单号
	nextID  = 1
	reached int // 进到 handler 的调用数（应用层自己数的口径）
	okCount int // 其中返回 2xx 的
	replays int // 其中被幂等键挡下来的
)

// introspect 用平台自己的 client 凭证去问授权服务器：这枚令牌现在还算不算数。
func introspect(token string) (bool, error) {
	form := url.Values{
		"token":           {token},
		"token_type_hint": {"access_token"},
		"client_id":       {"platform-api"},
		"client_secret":   {"platform-api-secret"},
	}
	resp, err := http.PostForm(kcBase+"/realms/"+realm+"/protocol/openid-connect/token/introspect", form)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	var body struct {
		Active bool   `json:"active"`
		Sub    string `json:"sub"`
		User   string `json:"username"`
		Scope  string `json:"scope"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return false, err
	}
	if body.Active && body.User != "" {
		log.Printf("introspect: active=true user=%s scope=%q", body.User, body.Scope)
	}
	return body.Active, nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func requireToken(next func(w http.ResponseWriter, r *http.Request, sub string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		reached++
		mu.Unlock()

		auth := r.Header.Get("Authorization")
		token, ok := strings.CutPrefix(auth, "Bearer ")
		if !ok || token == "" {
			writeJSON(w, 401, map[string]string{"error": "missing_bearer_token"})
			return
		}
		active, err := introspect(token)
		if err != nil {
			writeJSON(w, 503, map[string]string{"error": "introspection_unavailable", "detail": err.Error()})
			return
		}
		if !active {
			writeJSON(w, 401, map[string]string{"error": "invalid_token",
				"detail": "令牌不存在、已过期或被撤销"})
			return
		}
		mu.Lock()
		okCount++
		mu.Unlock()
		next(w, r, "alice")
	}
}

func createOrder(w http.ResponseWriter, r *http.Request, sub string) {
	var in struct {
		Amount int `json:"amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Amount <= 0 {
		writeJSON(w, 400, map[string]string{"error": "amount 必须是正整数"})
		return
	}
	key := r.Header.Get("X-Idempotency-Key")

	mu.Lock()
	defer mu.Unlock()
	if key != "" {
		if id, seen := idem[key]; seen {
			replays++
			w.Header().Set("Idempotent-Replay", "true")
			writeJSON(w, 200, orders[id])
			return
		}
	}
	o := order{ID: fmt.Sprintf("ord_%03d", nextID), Amount: in.Amount, Status: "created"}
	nextID++
	orders[o.ID] = o
	if key != "" {
		idem[key] = o.ID
	}
	writeJSON(w, 201, o)
}

// stats 给对账用：应用层自己数到的调用数（口径和网关日志不是一回事）
func stats(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	defer mu.Unlock()
	writeJSON(w, 200, map[string]int{
		"reached_handler": reached,
		"status_2xx":      okCount,
		"idem_replay":     replays,
	})
}

// reset 只清计数，不清订单：计量实验前把两个口径的起点对齐
func reset(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	defer mu.Unlock()
	reached, okCount, replays = 0, 0, 0
	writeJSON(w, 200, map[string]string{"reset": "ok"})
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("POST /v1/orders", requireToken(createOrder))
	mux.HandleFunc("GET /internal/stats", stats)
	mux.HandleFunc("POST /internal/reset", reset)
	log.Printf("platform api on %s, keycloak %s realm=%s", listenAddr, kcBase, realm)
	log.Fatal(http.ListenAndServe(listenAddr, mux))
}

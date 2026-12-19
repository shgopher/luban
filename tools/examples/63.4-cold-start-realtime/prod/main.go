package main

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

type item struct {
	ID      string
	Cat     string
	Offline float64 // 离线 T+1 快照里的点击率
}

// 6 个老物品 + 2 个刚上线的新品（离线快照里没有它们）
var catalog = []item{
	{"item-01", "数码", 0.12},
	{"item-02", "数码", 0.20},
	{"item-03", "家居", 0.08},
	{"item-04", "家居", 0.15},
	{"item-05", "服饰", 0.05},
	{"item-06", "服饰", 0.10},
	{"item-07", "数码", 0},
	{"item-08", "家居", 0},
}

var newItems = []string{"item-07", "item-08"}
var hotFallback = []string{"item-02", "item-04"}

var byID = func() map[string]item {
	m := make(map[string]item, len(catalog))
	for _, it := range catalog {
		m[it.ID] = it
	}
	return m
}()

type config struct {
	listen       string
	instance     string
	redisAddr    string
	quotaPerMin  int
	epsPct       int
	quotaMode    string // lua（默认，原子） | naive（GET 后 SET，有竞态）
	quotaKeyMode string // minute（默认） | fixed（固定 key，不过期）
	redisTimeout time.Duration
	liveTTL      time.Duration
	recentTTL    time.Duration
	recentMins   int
}

func envInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func loadConfig() config {
	return config{
		listen:       getenv("LISTEN_ADDR", ":8080"),
		instance:     getenv("INSTANCE", "app1"),
		redisAddr:    getenv("REDIS_ADDR", "127.0.0.1:6379"),
		quotaPerMin:  envInt("QUOTA_PER_MIN", 10),
		epsPct:       envInt("EPSILON_PCT", 10),
		quotaMode:    getenv("QUOTA_MODE", "lua"),
		quotaKeyMode: getenv("QUOTA_KEY_MODE", "minute"),
		redisTimeout: time.Duration(envInt("REDIS_TIMEOUT_MS", 150)) * time.Millisecond,
		liveTTL:      time.Duration(envInt("LIVE_TTL_SEC", 3600)) * time.Second,
		recentTTL:    time.Duration(envInt("RECENT_TTL_SEC", 600)) * time.Second,
		recentMins:   envInt("RECENT_WINDOW_MIN", 5),
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func newRedis(cfg config) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:         cfg.redisAddr,
		DialTimeout:  cfg.redisTimeout,
		ReadTimeout:  cfg.redisTimeout,
		WriteTimeout: cfg.redisTimeout,
		MaxRetries:   -1, // 不重试：拖一个 150ms 的截止时间就够了，别把故障放大
	})
}

func clearRecKeys(ctx context.Context, rdb *redis.Client) error {
	var cursor uint64
	for {
		keys, next, err := rdb.Scan(ctx, cursor, "rec:*", 100).Result()
		if err != nil {
			return err
		}
		if len(keys) > 0 {
			if err := rdb.Del(ctx, keys...).Err(); err != nil {
				return err
			}
		}
		if next == 0 {
			return nil
		}
		cursor = next
	}
}

func seed(ctx context.Context, rdb *redis.Client) error {
	if err := clearRecKeys(ctx, rdb); err != nil {
		return err
	}
	pipe := rdb.Pipeline()
	for _, it := range catalog {
		pipe.HSet(ctx, "rec:item_cat", it.ID, it.Cat)
		if it.Offline > 0 {
			pipe.HSet(ctx, "rec:offline_ctr", it.ID, it.Offline)
		}
	}
	pipe.Set(ctx, "rec:cfg:explore", "1", 0)
	pipe.Set(ctx, "rec:new_cursor", 0, 0)
	_, err := pipe.Exec(ctx)
	return err
}

var quotaScript = redis.NewScript(`
local used = tonumber(redis.call('GET', KEYS[1]) or '0')
if used >= tonumber(ARGV[1]) then return 0 end
redis.call('INCR', KEYS[1])
if used == 0 and tonumber(ARGV[2]) > 0 then redis.call('PEXPIRE', KEYS[1], tonumber(ARGV[2])) end
return 1
`)

func quotaKey(cfg config, now time.Time) string {
	if cfg.quotaKeyMode == "fixed" {
		return "rec:quota" // 故意不加分钟、不设过期：复现“探索永远关闭”的 bug
	}
	return fmt.Sprintf("rec:quota:%d", now.Unix()/60)
}

// takeQuota 是全局探索配额：同一分钟里最多放行 cfg.quotaPerMin 次探索。
func takeQuota(ctx context.Context, rdb *redis.Client, cfg config) (bool, error) {
	key := quotaKey(cfg, time.Now())
	ttlMs := 120000
	if cfg.quotaKeyMode == "fixed" {
		ttlMs = 0 // 故意不设过期：复现“探索永远关闭”的 bug
	}
	if cfg.quotaMode == "naive" {
		// 故意写成 GET 再 SET 的两步：高并发下多个实例读到同一个旧值，一起放行
		used, err := rdb.Get(ctx, key).Int()
		if err != nil && err != redis.Nil {
			return false, err
		}
		if used >= cfg.quotaPerMin {
			return false, nil
		}
		if err := rdb.Set(ctx, key, used+1, time.Duration(ttlMs)*time.Millisecond).Err(); err != nil {
			return false, err
		}
		return true, nil
	}
	n, err := quotaScript.Run(ctx, rdb, []string{key}, cfg.quotaPerMin, ttlMs).Int()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

func hashPct(s string) int {
	h := fnv.New32a()
	h.Write([]byte(s))
	return int(h.Sum32() % 100)
}

func recentCat(ctx context.Context, rdb *redis.Client, cfg config, user string) (string, error) {
	nowMin := time.Now().Unix() / 60
	pipe := rdb.Pipeline()
	cmds := make([]*redis.MapStringStringCmd, 0, cfg.recentMins)
	for i := 0; i < cfg.recentMins; i++ {
		k := fmt.Sprintf("rec:recent:%s:cat:%d", user, nowMin-int64(i))
		cmds = append(cmds, pipe.HGetAll(ctx, k))
	}
	if _, err := pipe.Exec(ctx); err != nil && err != redis.Nil {
		return "", err
	}
	total := map[string]int64{}
	for _, c := range cmds {
		for cat, v := range c.Val() {
			n, _ := strconv.ParseInt(v, 10, 64)
			total[cat] += n
		}
	}
	best, bestN := "", int64(0)
	for _, it := range catalog { // 按目录顺序遍历，平局时结果稳定
		if total[it.Cat] > bestN {
			best, bestN = it.Cat, total[it.Cat]
		}
	}
	return best, nil
}

type pick struct {
	item   string
	reason string
	score  float64
}

// pickExploit 选“当前最值得利用”的物品：实时 CTR（有曝光就算）优先，没有就用离线快照；
// 再给“用户最近分钟点过的类目”加 0.25 分，模拟实时行为特征。
func pickExploit(ctx context.Context, rdb *redis.Client, recent string) (pick, error) {
	offline, err := rdb.HGetAll(ctx, "rec:offline_ctr").Result()
	if err != nil {
		return pick{}, err
	}
	pipe := rdb.Pipeline()
	liveCmds := make([]*redis.MapStringStringCmd, len(catalog))
	for i, it := range catalog {
		liveCmds[i] = pipe.HGetAll(ctx, "rec:ctr:live:"+it.ID)
	}
	if _, err := pipe.Exec(ctx); err != nil && err != redis.Nil {
		return pick{}, err
	}
	best := pick{score: -1}
	for i, it := range catalog {
		ctr, reason := 0.0, "offline_ctr"
		if v, ok := offline[it.ID]; ok {
			ctr, _ = strconv.ParseFloat(v, 64)
		}
		shown, _ := strconv.ParseInt(liveCmds[i].Val()["shown"], 10, 64)
		clicks, _ := strconv.ParseInt(liveCmds[i].Val()["clicks"], 10, 64)
		if shown > 0 {
			ctr, reason = float64(clicks)/float64(shown), "live_ctr"
		}
		score := ctr
		if recent != "" && it.Cat == recent {
			score += 0.25
			reason = "recent_cat_boost"
		}
		if score > best.score {
			best = pick{item: it.ID, reason: reason, score: score}
		}
	}
	return best, nil
}

var fallbackSeq atomic.Uint64

type recResp struct {
	Instance string  `json:"instance"`
	User     string  `json:"user"`
	Item     string  `json:"item"`
	Mode     string  `json:"mode"` // exploit | explore | fallback
	Reason   string  `json:"reason"`
	Score    float64 `json:"score"`
	Degraded bool    `json:"degraded"`
}

type eventReq struct {
	User string `json:"user"`
	Item string `json:"item"`
	Type string `json:"type"` // show | click
}

type eventResp struct {
	Instance  string  `json:"instance"`
	Item      string  `json:"item"`
	Shown     int64   `json:"shown"`
	Clicks    int64   `json:"clicks"`
	LiveCTR   float64 `json:"live_ctr"`
	RecentCat string  `json:"recent_cat,omitempty"`
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (cfg config) recommendHandler(rdb *redis.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), cfg.redisTimeout)
		defer cancel()

		user := r.URL.Query().Get("user")
		if user == "" {
			user = "u1"
		}
		rid := r.URL.Query().Get("rid")
		if rid == "" {
			rid = strconv.FormatInt(time.Now().UnixNano(), 10)
		}

		respond := func(mode, reason, it string, score float64, degraded bool) {
			writeJSON(w, http.StatusOK, recResp{
				Instance: cfg.instance, User: user, Item: it, Mode: mode,
				Reason: reason, Score: score, Degraded: degraded,
			})
		}

		enabledVal, err := rdb.Get(ctx, "rec:cfg:explore").Result()
		if err != nil && err != redis.Nil {
			log.Printf("WARN redis get cfg: %v; fallback to hot list", err)
			it := hotFallback[fallbackSeq.Add(1)%uint64(len(hotFallback))]
			respond("fallback", "redis_unavailable", it, 0, true)
			return
		}
		exploreEnabled := enabledVal != "0"

		if exploreEnabled && cfg.epsPct > 0 && hashPct(rid) < cfg.epsPct {
			ok, err := takeQuota(ctx, rdb, cfg)
			if err != nil {
				log.Printf("WARN redis quota: %v; fallback to hot list", err)
				it := hotFallback[fallbackSeq.Add(1)%uint64(len(hotFallback))]
				respond("fallback", "redis_unavailable", it, 0, true)
				return
			}
			if ok {
				idx, err := rdb.Incr(ctx, "rec:new_cursor").Result()
				if err != nil {
					log.Printf("WARN redis cursor: %v; fallback to hot list", err)
					it := hotFallback[fallbackSeq.Add(1)%uint64(len(hotFallback))]
					respond("fallback", "redis_unavailable", it, 0, true)
					return
				}
				it := newItems[int(idx-1)%len(newItems)]
				respond("explore", "explore_quota", it, 0, false)
				return
			}
			// 配额用完了：这次退回利用，不能报错也不能硬探索
		}

		recent, err := recentCat(ctx, rdb, cfg, user)
		if err != nil {
			log.Printf("WARN redis recent: %v; fallback to hot list", err)
			it := hotFallback[fallbackSeq.Add(1)%uint64(len(hotFallback))]
			respond("fallback", "redis_unavailable", it, 0, true)
			return
		}
		p, err := pickExploit(ctx, rdb, recent)
		if err != nil {
			log.Printf("WARN redis pick: %v; fallback to hot list", err)
			it := hotFallback[fallbackSeq.Add(1)%uint64(len(hotFallback))]
			respond("fallback", "redis_unavailable", it, 0, true)
			return
		}
		respond("exploit", p.reason, p.item, p.score, false)
	}
}

func (cfg config) eventHandler(rdb *redis.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), cfg.redisTimeout)
		defer cancel()

		var req eventReq
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad json"})
			return
		}
		it, ok := byID[req.Item]
		if !ok || req.User == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown item or empty user"})
			return
		}
		field := ""
		switch req.Type {
		case "show":
			field = "shown"
		case "click":
			field = "clicks"
		default:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "type must be show or click"})
			return
		}
		liveKey := "rec:ctr:live:" + req.Item
		pipe := rdb.Pipeline()
		pipe.HIncrBy(ctx, liveKey, field, 1)
		pipe.Expire(ctx, liveKey, cfg.liveTTL)
		recentCatName := ""
		if req.Type == "click" {
			// 近线窗口：按分钟分桶记“点了哪个类目”，TTL 10 分钟；服务读最近 5 个桶
			recentCatName = it.Cat
			rk := fmt.Sprintf("rec:recent:%s:cat:%d", req.User, time.Now().Unix()/60)
			pipe.HIncrBy(ctx, rk, it.Cat, 1)
			pipe.Expire(ctx, rk, cfg.recentTTL)
		}
		if _, err := pipe.Exec(ctx); err != nil {
			log.Printf("WARN redis event: %v", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "redis unavailable"})
			return
		}
		vals, err := rdb.HMGet(ctx, liveKey, "shown", "clicks").Result()
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "redis unavailable"})
			return
		}
		shown := parseInt(vals[0])
		clicks := parseInt(vals[1])
		ctr := 0.0
		if shown > 0 {
			ctr = float64(clicks) / float64(shown)
		}
		writeJSON(w, http.StatusOK, eventResp{
			Instance: cfg.instance, Item: req.Item, Shown: shown, Clicks: clicks,
			LiveCTR: ctr, RecentCat: recentCatName,
		})
	}
}

func parseInt(v any) int64 {
	if s, ok := v.(string); ok {
		n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		return n
	}
	return 0
}

func main() {
	cfg := loadConfig()
	rdb := newRedis(cfg)

	if len(os.Args) > 1 && os.Args[1] == "-seed" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := seed(ctx, rdb); err != nil {
			log.Fatalf("seed: %v", err)
		}
		fmt.Printf("seeded %d items into %s; new items: %s\n", len(catalog), cfg.redisAddr, strings.Join(newItems, ","))
		return
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/recommend", cfg.recommendHandler(rdb))
	mux.HandleFunc("/event", cfg.eventHandler(rdb))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), cfg.redisTimeout)
		defer cancel()
		if err := rdb.Ping(ctx).Err(); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"redis": "down"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"redis": "ok"})
	})

	log.Printf("instance=%s listen=%s redis=%s quota=%d/min eps=%d%% quota_mode=%s quota_key=%s timeout=%s",
		cfg.instance, cfg.listen, cfg.redisAddr, cfg.quotaPerMin, cfg.epsPct, cfg.quotaMode, cfg.quotaKeyMode, cfg.redisTimeout)
	if err := http.ListenAndServe(cfg.listen, mux); err != nil {
		log.Fatal(err)
	}
}

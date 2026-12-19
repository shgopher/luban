// 63.5 生产版：从 Redis 热加载实验配置，按 uid 稳定分桶，暴露 Prometheus 指标。
// 只用标准库 + github.com/redis/go-redis/v9（v9.7.0）。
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
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

const defaultKey = "ab:exp:63.5"

// Config 是实验配置，整份 JSON 存在 Redis 的一个字符串 key 里。
type Config struct {
	ID         string `json:"id"`
	Salt       string `json:"salt"`
	TrafficPct int    `json:"traffic_pct"` // 进入实验的总流量百分比（0-100）
	SplitPct   int    `json:"split_pct"`   // 实验流量里分给实验组的百分比（0-100）
	Enabled    bool   `json:"enabled"`     // false 相当于一键回滚：所有人走旧策略
}

type state struct {
	mu      sync.RWMutex
	cfg     Config
	haveCfg bool

	control      atomic.Int64
	treatment    atomic.Int64
	configErrors atomic.Int64
	fallback     atomic.Int64
	reloads      atomic.Int64
	lastOK       atomic.Int64
}

// bucketOf 把用户稳定映射到 0..9999：同一个 uid + salt 永远得到同一个桶。
func bucketOf(uid, salt string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(uid + ":" + salt))
	return h.Sum32() % 10000
}

func (s *state) apply(cfg Config) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.haveCfg || s.cfg != cfg {
		s.cfg = cfg
		s.haveCfg = true
		s.control.Store(0) // 配置变了，曝光计数从新窗口开始
		s.treatment.Store(0)
		s.reloads.Add(1)
		log.Printf("config applied: id=%s salt=%s traffic_pct=%d split_pct=%d enabled=%v (exposure counters reset)",
			cfg.ID, cfg.Salt, cfg.TrafficPct, cfg.SplitPct, cfg.Enabled)
	}
}

func (s *state) decide(uid string) (bucket uint32, variation, reason string) {
	s.mu.RLock()
	have, cfg := s.haveCfg, s.cfg
	s.mu.RUnlock()
	if !have {
		s.fallback.Add(1)
		return 0, "baseline", "config_unavailable"
	}
	b := bucketOf(uid, cfg.Salt)
	if !cfg.Enabled {
		return b, "baseline", "kill_switch"
	}
	trafficBuckets := uint32(cfg.TrafficPct * 100)
	if b >= trafficBuckets {
		return b, "baseline", "out_of_experiment"
	}
	treatBuckets := trafficBuckets * uint32(cfg.SplitPct) / 100
	if b < treatBuckets {
		s.treatment.Add(1)
		return b, "treatment", "in_experiment"
	}
	s.control.Add(1)
	return b, "control", "in_experiment"
}

func (s *state) metrics() string {
	s.mu.RLock()
	have, cfg := s.haveCfg, s.cfg
	s.mu.RUnlock()
	enabled, traffic, split := "false", 0, 0
	if have {
		enabled = strconv.FormatBool(cfg.Enabled)
		traffic, split = cfg.TrafficPct, cfg.SplitPct
	}
	return fmt.Sprintf(`# HELP ab_exposure_count 当前配置窗口内进入实验的用户数（control/treatment）
# TYPE ab_exposure_count gauge
ab_exposure_count{variation="control"} %d
ab_exposure_count{variation="treatment"} %d
# HELP ab_config_last_success_timestamp_seconds 最近一次成功从 Redis 读配置的 Unix 秒
# TYPE ab_config_last_success_timestamp_seconds gauge
ab_config_last_success_timestamp_seconds %d
# HELP ab_config_info 当前生效的配置摘要（值恒为 1）
# TYPE ab_config_info gauge
ab_config_info{enabled="%s",traffic_pct="%d",split_pct="%d"} 1
# HELP ab_config_errors_total 读取配置失败累计次数
# TYPE ab_config_errors_total counter
ab_config_errors_total %d
# HELP ab_fallback_total 无可用配置时退回旧策略的请求数
# TYPE ab_fallback_total counter
ab_fallback_total{reason="config_unavailable"} %d
# HELP ab_config_reloads_total 配置变更生效次数
# TYPE ab_config_reloads_total counter
ab_config_reloads_total %d
`, s.control.Load(), s.treatment.Load(), s.lastOK.Load(), enabled, traffic, split,
		s.configErrors.Load(), s.fallback.Load(), s.reloads.Load())
}

func main() {
	redisAddr := getenv("REDIS_ADDR", "redis:6379")
	listenAddr := getenv("LISTEN_ADDR", ":8080")
	key := getenv("EXP_KEY", defaultKey)
	refresh, err := time.ParseDuration(getenv("CONFIG_REFRESH", "1s"))
	if err != nil {
		log.Fatalf("bad CONFIG_REFRESH: %v", err)
	}

	rdb := redis.NewClient(&redis.Options{Addr: redisAddr})
	st := &state{}

	// 后台循环：每秒从 Redis 读一次配置。失败时保留上一次成功的配置（降级可用），
	// 只有从未成功读到时才退回旧策略。
	go func() {
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
			raw, err := rdb.Get(ctx, key).Result()
			cancel()
			if err != nil {
				st.configErrors.Add(1)
				log.Printf("config refresh failed: %v (cached=%v)", err, st.hasConfig())
			} else {
				var cfg Config
				if err := json.Unmarshal([]byte(raw), &cfg); err != nil ||
					cfg.TrafficPct < 0 || cfg.TrafficPct > 100 || cfg.SplitPct < 0 || cfg.SplitPct > 100 || cfg.Salt == "" {
					st.configErrors.Add(1)
					log.Printf("config invalid: %v raw=%q", err, raw)
				} else {
					st.lastOK.Store(time.Now().Unix())
					st.apply(cfg)
				}
			}
			time.Sleep(refresh)
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/decide", func(w http.ResponseWriter, r *http.Request) {
		uid := r.URL.Query().Get("uid")
		if uid == "" {
			http.Error(w, "missing uid", http.StatusBadRequest)
			return
		}
		b, variation, reason := st.decide(uid)
		st.mu.RLock()
		expID, salt := st.cfg.ID, st.cfg.Salt
		st.mu.RUnlock()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"uid":%q,"bucket":%d,"variation":%q,"reason":%q,"experiment":%q,"salt":%q}`+"\n",
			uid, b, variation, reason, expID, salt)
	})
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		fmt.Fprint(w, st.metrics())
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})

	log.Printf("ab-service listening on %s, redis=%s key=%s refresh=%s", listenAddr, redisAddr, key, refresh)
	log.Fatal(http.ListenAndServe(listenAddr, mux))
}

func (s *state) hasConfig() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.haveCfg
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
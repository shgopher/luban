// feature 是精排的「模型 + 特征」服务：收粗排候选，批量读 Redis 里的物品特征，打分后返回 Top20。
// FAULT_DELAY_MS 不是推荐系统的功能，而是实验用的故障注入旋钮：模拟特征服务变慢。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"time"

	"luban631/internal/redisx"
)

type scoreReq struct {
	UID   string `json:"uid"`
	Items []struct {
		ID     string  `json:"id"`
		Coarse float64 `json:"coarse"`
	} `json:"items"`
}

type scored struct {
	ID    string  `json:"id"`
	Cat   string  `json:"cat"`
	Score float64 `json:"score"`
}

type scoreResp struct {
	Items []scored `json:"items"`
}

type feature struct {
	ID      string  `json:"id"`
	Cat     string  `json:"cat"`
	Quality float64 `json:"quality"`
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func main() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6379"
	}
	listen := os.Getenv("LISTEN")
	if listen == "" {
		listen = ":8081"
	}
	delay := time.Duration(envInt("FAULT_DELAY_MS", 0)) * time.Millisecond
	topN := envInt("TOP_N", 20)
	cli := &redisx.Client{Addr: addr}

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("/score", func(w http.ResponseWriter, r *http.Request) {
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return // 调用方超时走了，这里不再白算
			}
		}
		var req scoreReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		// 批量取特征：200 个 GET 走一条管道，比 200 次往返快一个量级。
		cmds := make([][]string, len(req.Items))
		for i, it := range req.Items {
			cmds[i] = []string{"GET", "rec:item:" + it.ID}
		}
		replies, err := cli.Pipeline(ctx, cmds)
		if err != nil {
			http.Error(w, "feature store: "+err.Error(), http.StatusBadGateway)
			return
		}
		out := make([]scored, 0, len(req.Items))
		for i, it := range req.Items {
			raw := redisx.ToString(replies[i])
			if raw == "" {
				continue
			}
			var f feature
			if json.Unmarshal([]byte(raw), &f) != nil {
				continue
			}
			// 演示用“模型”：0.7×质量 + 0.3×粗排分；真实精排换成一个深度模型即可，接口不变。
			out = append(out, scored{ID: it.ID, Cat: f.Cat, Score: 0.7*f.Quality + 0.3*it.Coarse})
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].Score != out[j].Score {
				return out[i].Score > out[j].Score
			}
			return out[i].ID < out[j].ID
		})
		if topN < len(out) {
			out = out[:topN]
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(scoreResp{Items: out})
	})

	fmt.Printf("feature: listen=%s redis=%s top_n=%d fault_delay_ms=%d\n", listen, addr, topN, delay.Milliseconds())
	if err := http.ListenAndServe(listen, mux); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// rec 是推荐在线服务：一个请求内串起「多路并行召回 → 粗排 → 精排（远程调用）→ 重排」，
// 整条链路带 deadline；任何一段超时或失败，都在预留的兜底预算里返回热门榜，而不是白屏。
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"luban631/internal/redisx"
)

type outItem struct {
	ID    string  `json:"id"`
	Cat   string  `json:"cat,omitempty"`
	Score float64 `json:"score,omitempty"`
}

type result struct {
	UID            string             `json:"uid"`
	Items          []outItem          `json:"items"`
	Degraded       bool               `json:"degraded"`
	Reason         string             `json:"reason,omitempty"`
	FallbackSource string             `json:"fallback_source,omitempty"`
	Mode           string             `json:"mode"`
	StagesMS       map[string]float64 `json:"stages_ms,omitempty"`
	ElapsedMS      float64            `json:"elapsed_ms"`
}

type server struct {
	cli           *redisx.Client
	featureURL    string
	budget        time.Duration
	reserve       time.Duration
	recallTimeout time.Duration
	fineTimeout   time.Duration

	mu       sync.RWMutex
	lastGood []string
}

func envMs(key string, def int) time.Duration {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return time.Duration(n) * time.Millisecond
		}
	}
	return time.Duration(def) * time.Millisecond
}

func msSince(t time.Time) float64 {
	return float64(time.Since(t).Microseconds()) / 1000
}

func hashID(id string) int {
	h := 0
	for _, c := range id {
		h = (h*31 + int(c)) % 100000
	}
	return h
}

func (s *server) saveLastGood(ids []string) {
	cp := append([]string(nil), ids...)
	s.mu.Lock()
	s.lastGood = cp
	s.mu.Unlock()
}

func (s *server) getLastGood() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]string(nil), s.lastGood...)
}

// degrade 在兜底预留（默认 20ms）里取热门榜；Redis 也挂了就用上一次成功结果的快照，再不行用静态列表。
func (s *server) degrade(uid, mode, reason string, start time.Time) result {
	ctx, cancel := context.WithTimeout(context.Background(), s.reserve)
	defer cancel()

	source := ""
	var ids []string
	if v, err := s.cli.Do(ctx, "ZREVRANGE", "rec:hot", "0", "9"); err == nil {
		ids = redisx.ToStrings(v)
		if len(ids) > 0 {
			source = "redis:rec:hot"
			s.saveLastGood(ids)
		}
	}
	if len(ids) == 0 {
		if snap := s.getLastGood(); len(snap) > 0 {
			ids, source = snap, "memory:last_good"
		} else {
			ids, source = []string{"1001", "1002", "1003", "1004", "1005", "1006", "1007", "1008", "1009", "1010"}, "static"
		}
	}
	items := make([]outItem, 0, len(ids))
	for _, id := range ids {
		items = append(items, outItem{ID: id})
	}
	elapsed := msSince(start)
	fmt.Printf("[rec] uid=%s mode=%s degraded=true reason=%s fallback_source=%s items=%d total=%.1fms\n",
		uid, mode, reason, source, len(items), elapsed)
	return result{
		UID: uid, Items: items, Degraded: true, Reason: reason,
		FallbackSource: source, Mode: mode, ElapsedMS: elapsed,
	}
}

func (s *server) recallHot(ctx context.Context) ([]string, error) {
	v, err := s.cli.Do(ctx, "ZREVRANGE", "rec:hot", "0", "599")
	return redisx.ToStrings(v), err
}

func (s *server) recallInterest(ctx context.Context, uid string) ([]string, error) {
	v, err := s.cli.Do(ctx, "SMEMBERS", "rec:user:"+uid+":tags")
	if err != nil {
		return nil, err
	}
	tags := redisx.ToStrings(v)
	if len(tags) == 0 {
		return nil, nil
	}
	args := []string{"SUNION"}
	for _, t := range tags {
		args = append(args, "rec:tag:"+t)
	}
	v, err = s.cli.Do(ctx, args...)
	return redisx.ToStrings(v), err
}

func (s *server) recallFresh(ctx context.Context) ([]string, error) {
	v, err := s.cli.Do(ctx, "LRANGE", "rec:fresh", "0", "399")
	return redisx.ToStrings(v), err
}

type candState struct {
	hotPos, freshPos int
	interest         bool
}

type scoredReq struct {
	ID     string  `json:"id"`
	Coarse float64 `json:"coarse"`
}

type fineReq struct {
	UID   string      `json:"uid"`
	Items []scoredReq `json:"items"`
}

type fineItem struct {
	ID    string  `json:"id"`
	Cat   string  `json:"cat"`
	Score float64 `json:"score"`
}

type fineResp struct {
	Items []fineItem `json:"items"`
}

func (s *server) handle(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	uid := r.URL.Query().Get("uid")
	if uid == "" {
		uid = "u1"
	}

	// 工作预算 = 总预算 - 兜底预留；到点就取消，后面的阶段不再等。
	ctx, cancel := context.WithTimeout(r.Context(), s.budget-s.reserve)
	defer cancel()

	// 降级开关放在 Redis：改一个 key 就能全量切到热门榜，不用重启服务。
	mode := "full"
	mctx, mcancel := context.WithTimeout(ctx, 5*time.Millisecond)
	if v, err := s.cli.Do(mctx, "GET", "rec:cfg:mode"); err == nil {
		if sv := redisx.ToString(v); sv != "" {
			mode = sv
		}
	}
	mcancel()
	if mode == "hot_only" {
		s.write(w, s.degrade(uid, mode, "mode_hot_only", start))
		return
	}

	// 1) 三路召回并行：总耗时取最慢的一路，不是三路相加。
	chans := []struct {
		name string
		fn   func(context.Context) ([]string, error)
	}{
		{"hot", s.recallHot},
		{"interest", func(c context.Context) ([]string, error) { return s.recallInterest(c, uid) }},
		{"fresh", s.recallFresh},
	}
	type chRes struct {
		name string
		ids  []string
		err  error
	}
	resCh := make(chan chRes, len(chans))
	recallStart := time.Now()
	for _, ch := range chans {
		go func(name string, fn func(context.Context) ([]string, error)) {
			cctx, ccancel := context.WithTimeout(ctx, s.recallTimeout)
			defer ccancel()
			ids, err := fn(cctx)
			resCh <- chRes{name, ids, err}
		}(ch.name, ch.fn)
	}
	byID := map[string]*candState{}
	var errs []string
	for range chans {
		res := <-resCh
		if res.err != nil {
			errs = append(errs, res.name+": "+res.err.Error())
			continue
		}
		for i, id := range res.ids {
			st := byID[id]
			if st == nil {
				st = &candState{hotPos: -1, freshPos: -1}
				byID[id] = st
			}
			switch res.name {
			case "hot":
				if st.hotPos < 0 {
					st.hotPos = i
				}
			case "interest":
				st.interest = true
			case "fresh":
				if st.freshPos < 0 {
					st.freshPos = i
				}
			}
		}
	}
	recallMS := msSince(recallStart)
	if len(byID) == 0 {
		fmt.Printf("[rec] recall all failed: %s\n", strings.Join(errs, "; "))
		s.write(w, s.degrade(uid, mode, "recall_failed", start))
		return
	}

	// 2) 粗排：进程内轻量打分，从召回结果里留 200 条。
	coarseStart := time.Now()
	all := make([]scoredReq, 0, len(byID))
	for id, st := range byID {
		score := 0.0
		if st.hotPos >= 0 {
			score += 0.5 * float64(600-st.hotPos) / 600
		}
		if st.interest {
			score += 0.3
		}
		if st.freshPos >= 0 {
			score += 0.2 * float64(400-st.freshPos) / 400
		}
		score += float64(hashID(id)%50) / 1000 // 0~0.049 的确定性微扰
		all = append(all, scoredReq{ID: id, Coarse: score})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].Coarse != all[j].Coarse {
			return all[i].Coarse > all[j].Coarse
		}
		return all[i].ID < all[j].ID
	})
	if len(all) > 200 {
		all = all[:200]
	}
	coarseMS := msSince(coarseStart)

	// 3) 精排：远程调模型/特征服务，最多等 FINE_TIMEOUT_MS；超时立刻走兜底。
	fineStart := time.Now()
	body, _ := json.Marshal(fineReq{UID: uid, Items: all})
	fctx, fcancel := context.WithTimeout(ctx, s.fineTimeout)
	httpReq, err := http.NewRequestWithContext(fctx, http.MethodPost, s.featureURL, bytes.NewReader(body))
	if err == nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	var httpResp *http.Response
	if err == nil {
		httpResp, err = http.DefaultClient.Do(httpReq)
	}
	if err != nil {
		fcancel()
		reason := "fine_error"
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(fctx.Err(), context.DeadlineExceeded) {
			reason = "fine_timeout"
		}
		s.write(w, s.degrade(uid, mode, reason, start))
		return
	}
	var fr fineResp
	decErr := json.NewDecoder(httpResp.Body).Decode(&fr)
	httpResp.Body.Close()
	fcancel()
	fineMS := msSince(fineStart)
	if httpResp.StatusCode != http.StatusOK || decErr != nil {
		s.write(w, s.degrade(uid, mode, "fine_http_"+strconv.Itoa(httpResp.StatusCode), start))
		return
	}
	if len(fr.Items) == 0 {
		s.write(w, s.degrade(uid, mode, "fine_empty", start))
		return
	}

	// 4) 重排：先按「同一类目最多 2 条」挑；凑不满 10 条就把上限逐级放宽到 3、4……
	//    宁可少一点多样性，也不能让页面只出 4 条。
	rerankStart := time.Now()
	items := make([]outItem, 0, 10)
	capUsed := 0
	for limit := 2; limit <= len(fr.Items) && len(items) < 10; limit++ {
		seenCat := map[string]int{}
		items = items[:0]
		for _, it := range fr.Items {
			if seenCat[it.Cat] >= limit {
				continue
			}
			seenCat[it.Cat]++
			items = append(items, outItem{ID: it.ID, Cat: it.Cat, Score: it.Score})
			if len(items) == 10 {
				break
			}
		}
		capUsed = limit
	}
	rerankMS := msSince(rerankStart)
	if len(items) == 0 {
		s.write(w, s.degrade(uid, mode, "rerank_empty", start))
		return
	}

	elapsed := msSince(start)
	res := result{
		UID: uid, Items: items, Degraded: false, Mode: mode,
		StagesMS: map[string]float64{
			"recall": recallMS, "coarse": coarseMS, "fine": fineMS, "rerank": rerankMS, "total": elapsed,
		},
		ElapsedMS: elapsed,
	}
	fmt.Printf("[rec] uid=%s mode=%s degraded=false candidates=%d recall=%.1fms coarse=%.1fms fine=%.1fms rerank=%.1fms diversity_cap=%d items=%d total=%.1fms\n",
		uid, mode, len(byID), recallMS, coarseMS, fineMS, rerankMS, capUsed, len(items), elapsed)
	s.write(w, res)
}

func (s *server) write(w http.ResponseWriter, res result) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

func main() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6379"
	}
	featureURL := os.Getenv("FEATURE_URL")
	if featureURL == "" {
		featureURL = "http://127.0.0.1:8081/score"
	}
	listen := os.Getenv("LISTEN")
	if listen == "" {
		listen = ":8080"
	}
	s := &server{
		cli:           &redisx.Client{Addr: addr},
		featureURL:    featureURL,
		budget:        envMs("BUDGET_MS", 140),
		reserve:       envMs("RESERVE_MS", 20),
		recallTimeout: envMs("RECALL_TIMEOUT_MS", 25),
		fineTimeout:   envMs("FINE_TIMEOUT_MS", 35),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("/recommend", s.handle)

	fmt.Printf("[rec] listen=%s redis=%s feature=%s budget_ms=%d reserve_ms=%d recall_timeout_ms=%d fine_timeout_ms=%d\n",
		listen, addr, featureURL, s.budget.Milliseconds(), s.reserve.Milliseconds(),
		s.recallTimeout.Milliseconds(), s.fineTimeout.Milliseconds())
	if err := http.ListenAndServe(listen, mux); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

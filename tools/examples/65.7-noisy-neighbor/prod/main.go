// 65.7 噪声邻居与租户级可观测性：生产版指标服务 + 压测器。
// 一个进程两种模式：
//
//	-mode=serve  启动 HTTP 服务（:18080），/work 模拟租户请求，/metrics 暴露租户维度指标
//	-mode=load   向服务发压：-phase=A（无隔离）或 -phase=B（按租户限额），-secs 秒
//
// 服务内置 8 个 worker 的共享池（排队超过 200ms 返回 503）；管理接口 /admin 可热切换
// 租户配额开关（quota=0/1，用于回滚）、高基数标签开关（userlabel=0/1）。
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const (
	workMs    = 30
	queueWait = 200 * time.Millisecond
	workers   = 8
)

type tenantLimit struct {
	conc int
	rps  float64
}

var limits = map[string]tenantLimit{
	"t-001": {conc: 2, rps: 10},
	"t-002": {conc: 3, rps: 50},
	"t-003": {conc: 3, rps: 50},
}

type bucket struct {
	tokens float64
	last   time.Time
}

type series struct {
	m        sync.Mutex       // 每个租户一把锁，指标更新顺带互斥，够演示用
	requests map[string]int64 // status -> count
	le       []float64        // 直方图桶上界（秒）
	buckets  []int64          // 每个桶累计计数
	sum      float64          // 延迟总和（秒）
	count    int64            // 成功完成请求数
	cost     float64          // 分
	users    map[string]int64 // user_id -> count（演示高基数）
}

type server struct {
	mu          sync.Mutex
	quotaOn     atomic.Bool
	userLabelOn atomic.Bool
	tenants     map[string]*series
	buckets     []float64
	globalSem   chan struct{}
	limitMu     sync.Mutex
	tenantConc  map[string]int
	bucketsRate map[string]*bucket
}

func newServer() *server {
	les := []float64{0.01, 0.02, 0.03, 0.04, 0.05, 0.075, 0.1, 0.15, 0.2, 0.3, 0.5, 1.0, 2.0}
	s := &server{
		buckets:     les,
		tenants:     map[string]*series{},
		globalSem:   make(chan struct{}, workers),
		tenantConc:  map[string]int{},
		bucketsRate: map[string]*bucket{},
	}
	for _, t := range []string{"t-001", "t-002", "t-003"} {
		s.tenants[t] = s.newSeries(les)
	}
	return s
}

func (s *server) newSeries(les []float64) *series {
	return &series{
		requests: map[string]int64{},
		le:       les,
		buckets:  make([]int64, len(les)),
		users:    map[string]int64{},
	}
}

func (s *server) seriesFor(tenant string) *series {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss, ok := s.tenants[tenant]
	if !ok {
		ss = s.newSeries(s.buckets)
		s.tenants[tenant] = ss
	}
	return ss
}

// allow 令牌桶 + 每租户并发上限。返回 false 表示 429 限流。
func (s *server) allow(tenant string) bool {
	if !s.quotaOn.Load() {
		return true
	}
	lim, ok := limits[tenant]
	if !ok {
		lim = tenantLimit{conc: 4, rps: 50}
	}
	s.limitMu.Lock()
	defer s.limitMu.Unlock()
	now := time.Now()
	b := s.bucketsRate[tenant]
	if b == nil {
		b = &bucket{tokens: lim.rps, last: now}
		s.bucketsRate[tenant] = b
	}
	elapsed := now.Sub(b.last).Seconds()
	b.tokens = math.Min(lim.rps, b.tokens+elapsed*lim.rps)
	b.last = now
	if b.tokens < 1 || s.tenantConc[tenant] >= lim.conc {
		return false
	}
	b.tokens--
	s.tenantConc[tenant]++
	return true
}

func (s *server) release(tenant string) {
	s.limitMu.Lock()
	s.tenantConc[tenant]--
	s.limitMu.Unlock()
}

func (s *server) record(tenant, user, status string, dur time.Duration, cost float64) {
	ss := s.seriesFor(tenant)
	ss.m.Lock()
	defer ss.m.Unlock()
	ss.requests[status]++
	if status == "200" {
		sec := dur.Seconds()
		ss.sum += sec
		ss.count++
		for i, le := range ss.le {
			if sec <= le {
				ss.buckets[i]++
			}
		}
		ss.cost += cost
	}
	if s.userLabelOn.Load() && user != "" {
		ss.users[user]++
	}
}

func (s *server) handleWork(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tenant := q.Get("tenant")
	if tenant == "" {
		http.Error(w, "missing tenant", 400)
		return
	}
	user := q.Get("user")
	start := time.Now()
	if !s.allow(tenant) {
		w.Header().Set("X-Reject-Reason", "tenant-quota")
		w.WriteHeader(429)
		w.Write([]byte("429 tenant quota exceeded\n"))
		s.record(tenant, user, "429", 0, 0)
		return
	}
	// 共享 worker 池：最多等 200ms，等不到就 503
	acquired := false
	timer := time.NewTimer(queueWait)
	select {
	case s.globalSem <- struct{}{}:
		acquired = true
	case <-timer.C:
	}
	timer.Stop()
	if !acquired {
		if s.quotaOn.Load() {
			s.release(tenant)
		}
		w.WriteHeader(503)
		w.Write([]byte("503 queue wait exceeded\n"))
		s.record(tenant, user, "503", 0, 0)
		return
	}
	time.Sleep(workMs * time.Millisecond)
	<-s.globalSem
	if s.quotaOn.Load() {
		s.release(tenant)
	}
	dur := time.Since(start)
	w.WriteHeader(200)
	w.Write([]byte("ok\n"))
	s.record(tenant, user, "200", dur, float64(workMs)/100.0) // 100ms 工作量 = 1 分
}

func f2s(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func (s *server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	bw := bufio.NewWriter(w)
	defer bw.Flush()
	s.mu.Lock()
	names := make([]string, 0, len(s.tenants))
	for t := range s.tenants {
		names = append(names, t)
	}
	sort.Strings(names)
	tenants := make([]*series, len(names))
	for i, n := range names {
		tenants[i] = s.tenants[n]
	}
	s.mu.Unlock()

	fmt.Fprintln(bw, "# HELP http_requests_total 按租户与状态码统计的请求数")
	fmt.Fprintln(bw, "# TYPE http_requests_total counter")
	for i, n := range names {
		ss := tenants[i]
		ss.m.Lock()
		sts := make([]string, 0, len(ss.requests))
		for st := range ss.requests {
			sts = append(sts, st)
		}
		sort.Strings(sts)
		for _, st := range sts {
			fmt.Fprintf(bw, "http_requests_total{tenant=%q,status=%q} %d\n", n, st, ss.requests[st])
		}
		ss.m.Unlock()
	}
	fmt.Fprintln(bw, "# HELP http_request_duration_seconds 租户维度延迟直方图（仅成功请求）")
	fmt.Fprintln(bw, "# TYPE http_request_duration_seconds histogram")
	for i, n := range names {
		ss := tenants[i]
		ss.m.Lock()
		for j, le := range ss.le {
			fmt.Fprintf(bw, "http_request_duration_seconds_bucket{tenant=%q,le=%q} %d\n", n, f2s(le), ss.buckets[j])
		}
		fmt.Fprintf(bw, "http_request_duration_seconds_bucket{tenant=%q,le=\"+Inf\"} %d\n", n, ss.count)
		fmt.Fprintf(bw, "http_request_duration_seconds_sum{tenant=%q} %s\n", n, f2s(ss.sum))
		fmt.Fprintf(bw, "http_request_duration_seconds_count{tenant=%q} %d\n", n, ss.count)
		ss.m.Unlock()
	}
	fmt.Fprintln(bw, "# HELP tenant_cost_cents_total 按租户统计的资源成本（分）")
	fmt.Fprintln(bw, "# TYPE tenant_cost_cents_total counter")
	for i, n := range names {
		ss := tenants[i]
		ss.m.Lock()
		fmt.Fprintf(bw, "tenant_cost_cents_total{tenant=%q} %s\n", n, f2s(ss.cost))
		ss.m.Unlock()
	}
	if s.userLabelOn.Load() {
		fmt.Fprintln(bw, "# HELP tenant_user_requests_total 高基数反例：把 user_id 放进标签")
		fmt.Fprintln(bw, "# TYPE tenant_user_requests_total counter")
		for i, n := range names {
			ss := tenants[i]
			ss.m.Lock()
			for u, c := range ss.users {
				fmt.Fprintf(bw, "tenant_user_requests_total{tenant=%q,user=%q} %d\n", n, u, c)
			}
			ss.m.Unlock()
		}
	}
}

func (s *server) handleAdmin(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if v := q.Get("quota"); v != "" {
		s.quotaOn.Store(v == "1")
	}
	if v := q.Get("userlabel"); v != "" {
		on := v == "1"
		if on && !s.userLabelOn.Load() {
			s.mu.Lock()
			for _, ss := range s.tenants {
				ss.m.Lock()
				ss.users = map[string]int64{}
				ss.m.Unlock()
			}
			s.mu.Unlock()
		}
		s.userLabelOn.Store(on)
	}
	fmt.Fprintf(w, "quota=%v userlabel=%v\n", s.quotaOn.Load(), s.userLabelOn.Load())
}

func serve() {
	s := newServer()
	http.HandleFunc("/work", s.handleWork)
	http.HandleFunc("/metrics", s.handleMetrics)
	http.HandleFunc("/admin", s.handleAdmin)
	fmt.Println("listening :18080, quota=off, userlabel=off")
	if err := http.ListenAndServe(":18080", nil); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func get(url string) (int, string) {
	resp, err := http.Get(url)
	if err != nil {
		return 0, ""
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, ""
}

const backoff429 = 50 * time.Millisecond

func load(phase string, secs int, root string) {
	base := root + "/work"
	deadline := time.Now().Add(time.Duration(secs) * time.Second)
	var wg sync.WaitGroup
	// t-001：60 个并发循环，无间隔打满
	for i := 0; i < 60; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(deadline) {
				code, _ := get(fmt.Sprintf("%s?tenant=t-001&ms=30", base))
				if code == 429 { // 被限流后稍作退避，模拟守规矩的客户端
					time.Sleep(backoff429)
				}
			}
		}()
	}
	// t-002 / t-003：各 3 个并发，每次请求后睡 400ms（各约 7 QPS）
	for _, t := range []string{"t-002", "t-003"} {
		for i := 0; i < 3; i++ {
			wg.Add(1)
			go func(tenant string) {
				defer wg.Done()
				for time.Now().Before(deadline) {
					get(fmt.Sprintf("%s?tenant=%s&ms=30", base, tenant))
					time.Sleep(400 * time.Millisecond)
				}
			}(t)
		}
	}
	wg.Wait()
	fmt.Printf("phase %s load finished (%ds)\n", phase, secs)
}

func cardinalityLoad(secs int, root string) {
	base := root + "/work"
	client := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(time.Duration(secs) * time.Second)
	var wg sync.WaitGroup
	// 20 个并发，每个负责 25 个用户，共覆盖 500 个不同 user_id，每 5ms 发一个
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(u int) {
			defer wg.Done()
			for n := 0; time.Now().Before(deadline); n++ {
				user := (u*25 + n%25) % 500
				resp, err := client.Get(fmt.Sprintf("%s?tenant=t-001&ms=30&user=u-%04d", base, user))
				if err == nil {
					io.Copy(io.Discard, resp.Body)
					resp.Body.Close()
				}
				time.Sleep(5 * time.Millisecond)
			}
		}(i)
	}
	wg.Wait()
	fmt.Printf("cardinality load finished (%ds)\n", secs)
}

func main() {
	mode := flag.String("mode", "serve", "serve | load | cardload")
	phase := flag.String("phase", "A", "load phase label")
	secs := flag.Int("secs", 12, "load seconds")
	root := flag.String("base", "http://127.0.0.1:18080", "service base url")
	flag.Parse()
	switch *mode {
	case "serve":
		serve()
	case "load":
		load(*phase, *secs, *root)
	case "cardload":
		cardinalityLoad(*secs, *root)
	default:
		fmt.Fprintln(os.Stderr, "unknown mode")
		os.Exit(1)
	}
}

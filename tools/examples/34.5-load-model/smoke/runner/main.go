package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// 六种压测共用的客户端：smoke/load/stress/spike/soak/chaos。
// 只有 smoke 断言业务内容；其余四种压测报延迟与错误，chaos 看故障窗口。
type item struct {
	SKU   string `json:"sku"`
	Stock int    `json:"stock"`
}
type order struct {
	ID    int    `json:"id"`
	SKU   string `json:"sku"`
	Qty   int    `json:"qty"`
	Total int    `json:"total"`
}
type stat struct {
	planned, sent, done, bad int
	lat                      []time.Duration
	start, end               time.Time
}

var (
	client = &http.Client{Timeout: 2 * time.Second}
	outMu  sync.Mutex
	seq    uint64
)

func say(f string, a ...any) {
	outMu.Lock()
	fmt.Printf(f+"\n", a...)
	outMu.Unlock()
}
func call(method, url string) (int, []byte, error) {
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		return 0, nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return resp.StatusCode, b, err
}
func pct(xs []time.Duration, p float64) time.Duration {
	if len(xs) == 0 {
		return 0
	}
	ys := append([]time.Duration(nil), xs...)
	sort.Slice(ys, func(i, j int) bool { return ys[i] < ys[j] })
	i := int(float64(len(ys)-1) * p)
	return ys[i]
}
func rate(s stat) float64 {
	if s.end.IsZero() {
		return 0
	}
	return float64(s.done) / s.end.Sub(s.start).Seconds()
}
func errRate(s stat) float64 {
	if s.sent == 0 {
		return 0
	}
	return float64(s.bad) / float64(s.sent)
}
func report(label string, s stat) {
	say("%s planned=%d sent=%d done=%d bad=%d qps=%.1f p50=%s p99=%s err_rate=%.4f",
		label, s.planned, s.sent, s.done, s.bad, rate(s), pct(s.lat, .5), pct(s.lat, .99), errRate(s))
}

// open loop：到点就发，不等返回；延迟按「计划发出」记账。
func openLoop(targets []string, r int, dur time.Duration, label string) stat {
	start := time.Now()
	s := stat{start: start, end: start.Add(dur)}
	interval := time.Second / time.Duration(r)
	next := s.start
	var wg sync.WaitGroup
	var mu sync.Mutex
	for time.Now().Before(s.end) {
		planned := next
		s.planned++
		s.sent++
		wg.Add(1)
		go func(p time.Time) {
			defer wg.Done()
			u := targets[atomic.AddUint64(&seq, 1)%uint64(len(targets))] + "/items"
			begin := time.Now()
			code, _, err := call("GET", u)
			lat := time.Since(p)
			mu.Lock()
			if err != nil || code != 200 {
				s.bad++
			} else {
				s.done++
			}
			s.lat = append(s.lat, lat)
			mu.Unlock()
			_ = begin
		}(planned)
		next = next.Add(interval)
		if d := time.Until(next); d > 0 {
			time.Sleep(d)
		}
	}
	wg.Wait()
	s.end = time.Now()
	report(label, s)
	return s
}

// closed loop：每个虚拟用户完成一个再发下一个。
func closedLoop(target string, users int, dur time.Duration) stat {
	start := time.Now()
	s := stat{start: start, end: start.Add(dur)}
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i := 0; i < users; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(s.end) {
				p := time.Now()
				s.planned++
				s.sent++
				code, _, err := call("GET", target+"/items")
				mu.Lock()
				if err != nil || code != 200 {
					s.bad++
				} else {
					s.done++
				}
				s.lat = append(s.lat, time.Since(p))
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	s.end = time.Now()
	return s
}

func smokeChain(base string, user, qty int) bool {
	ok := true
	code, body, err := call("GET", base+"/healthz")
	if err != nil || code != 200 || !strings.Contains(string(body), `"status":"ok"`) {
		say("user=%d step=health FAIL code=%d err=%v", user, code, err)
		return false
	}
	say("user=%d step=health PASS 200", user)

	var ready struct {
		Ready bool `json:"ready"`
		Stock int  `json:"stock"`
	}
	code, body, err = call("GET", base+"/readyz")
	if err == nil {
		err = json.Unmarshal(body, &ready)
	}
	if err != nil || code != 200 || !ready.Ready {
		say("user=%d step=ready FAIL code=%d ready=%v stock=%d err=%v", user, code, ready.Ready, ready.Stock, err)
		return false
	}
	say("user=%d step=ready PASS stock=%d", user, ready.Stock)

	var it item
	code, body, err = call("GET", base+"/items")
	if err == nil {
		err = json.Unmarshal(body, &it)
	}
	if err != nil || code != 200 || it.Stock < qty {
		say("user=%d step=items FAIL code=%d stock=%d need=%d err=%v", user, code, it.Stock, qty, err)
		return false
	}
	say("user=%d step=items PASS sku=%s stock=%d", user, it.SKU, it.Stock)

	var o order
	code, body, err = call("POST", base+"/orders?qty="+strconv.Itoa(qty))
	if err == nil {
		err = json.Unmarshal(body, &o)
	}
	if err != nil || code != 201 || o.ID <= 0 || o.Total != 1000*qty {
		say("user=%d step=create FAIL code=%d id=%d total=%d err=%v body=%s", user, code, o.ID, o.Total, err, body)
		return false
	}
	say("user=%d step=create PASS id=%d total=%d", user, o.ID, o.Total)

	var got order
	code, body, err = call("GET", base+"/orders/"+strconv.Itoa(o.ID))
	if err == nil {
		err = json.Unmarshal(body, &got)
	}
	if err != nil || code != 200 || got.ID != o.ID || got.Total != o.Total {
		say("user=%d step=verify FAIL code=%d got=%+v err=%v", user, code, got, err)
		return false
	}
	say("user=%d step=verify PASS id=%d sku=%s total=%d", user, got.ID, got.SKU, got.Total)
	return ok
}

func runSmoke(base string, users, qty int) int {
	code, body, err := call("POST", base+"/reset")
	say("setup reset code=%d err=%v body=%s", code, err, strings.TrimSpace(string(body)))
	var wg sync.WaitGroup
	res := make([]bool, users)
	for i := 0; i < users; i++ {
		wg.Add(1)
		go func(j int) { defer wg.Done(); res[j] = smokeChain(base, j+1, qty) }(i)
	}
	wg.Wait()
	code, body, err = call("POST", base+"/reset")
	say("teardown reset code=%d err=%v body=%s", code, err, strings.TrimSpace(string(body)))
	pass, fail := 0, 0
	for _, ok := range res {
		if ok {
			pass++
		} else {
			fail++
		}
	}
	say("SUMMARY pass=%d fail=%d", pass, fail)
	if fail > 0 {
		return 1
	}
	return 0
}

func runStress(target string, steps []int, stage time.Duration) int {
	say("stress steps=%v stage=%s", steps, stage)
	var prevQ, prevP float64
	for i, c := range steps {
		s := closedLoop(target, c, stage)
		q, p := rate(s), float64(pct(s.lat, .99).Microseconds())/1000
		phase := "线性"
		if i > 0 && q < prevQ*1.10 && p > prevP*1.50 {
			phase = "拐点"
		}
		say("stage=%d concurrency=%d qps=%.1f p50=%s p99=%s phase=%s", i+1, c, q, pct(s.lat, .5), pct(s.lat, .99), phase)
		prevQ, prevP = q, p
	}
	return 0
}

func runSoak(targets []string, r int, dur time.Duration) int {
	var m0, m1 runtime.MemStats
	runtime.ReadMemStats(&m0)
	g0 := runtime.NumGoroutine()
	s := openLoop(targets, r, dur, "soak")
	runtime.ReadMemStats(&m1)
	g1 := runtime.NumGoroutine()
	say("SOAK heap_start=%.2fMB heap_end=%.2fMB goroutines=%d->%d", float64(m0.HeapAlloc)/1048576, float64(m1.HeapAlloc)/1048576, g0, g1)
	if s.bad > 0 || errRate(s) > 0.001 {
		return 1
	}
	return 0
}

func runChaos(targets []string, r int, windows int, win time.Duration) int {
	for i := 0; i < windows; i++ {
		s := openLoop(targets, r, win, fmt.Sprintf("window=%d", i+1))
		if errRate(s) > 0.01 {
			say("CHAOS window=%d degraded errors=%.4f", i+1, errRate(s))
		}
	}
	return 0
}

func main() {
	target := flag.String("target", "http://127.0.0.1:8080", "单目标根地址")
	targetsFlag := flag.String("targets", "", "多目标，逗号分隔；chaos 用")
	mode := flag.String("mode", "smoke", "smoke|load|stress|spike|soak|chaos")
	qty := flag.Int("qty", 1, "smoke 每用户下单数量")
	users := flag.Int("users", 1, "smoke/stress 并发用户数")
	rate := flag.Int("rate", 200, "open loop 目标 QPS")
	dur := flag.Duration("duration", 20*time.Second, "load/spike/soak 时长")
	stage := flag.Duration("stage", 3*time.Second, "stress 每档时长")
	stepsFlag := flag.String("steps", "1,2,4,8,16,32", "stress 并发档位")
	windows := flag.Int("windows", 6, "chaos 窗口数")
	flag.Parse()

	base := strings.TrimRight(*target, "/")
	tgts := []string{base}
	if *targetsFlag != "" {
		tgts = strings.Split(*targetsFlag, ",")
		for i := range tgts {
			tgts[i] = strings.TrimRight(tgts[i], "/")
		}
	}
	say("MODE=%s targets=%v users=%d rate=%d duration=%s", *mode, tgts, *users, *rate, *dur)

	var rc int
	switch *mode {
	case "smoke":
		rc = runSmoke(tgts[0], *users, *qty)
	case "load":
		s := openLoop(tgts, *rate, *dur, "LOAD")
		if pct(s.lat, .99) > 300*time.Millisecond || errRate(s) > 0.001 {
			rc = 1
		}
	case "stress":
		var steps []int
		for _, x := range strings.Split(*stepsFlag, ",") {
			n, _ := strconv.Atoi(strings.TrimSpace(x))
			steps = append(steps, n)
		}
		rc = runStress(tgts[0], steps, *stage)
	case "spike":
		one := *dur / 3
		say("SPIKE baseline")
		openLoop(tgts, *rate/10, one, "baseline")
		say("SPIKE spike")
		openLoop(tgts, *rate, one, "spike")
		say("SPIKE recovery")
		openLoop(tgts, *rate/10, one, "recovery")
	case "soak":
		rc = runSoak(tgts, int(float64(*rate)*0.7), *dur)
	case "chaos":
		rc = runChaos(tgts, *rate, *windows, *dur/time.Duration(*windows))
	default:
		say("unknown mode: %s", *mode)
		rc = 2
	}
	say("EXIT_CODE=%d", rc)
	os.Exit(rc)
}

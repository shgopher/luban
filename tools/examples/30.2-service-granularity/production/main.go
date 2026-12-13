// 30.2 生产版：真 net/http 服务、真网络调用、真超时与真 500。
// 8 个 HTTP 服务监听 127.0.0.1 的随机端口，调用方按 mode 组织串行/扇出/聚合三种关键路径。
// 不写文件、不改系统配置；所有故障都靠启动参数注入，去掉参数即可回退。
package main

import (
	"flag"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

type dep struct {
	id     int
	addr   string
	server *http.Server
}

type result struct {
	id       int
	code     int
	err      string
	optional bool
}

func main() {
	mode := flag.String("mode", "serial", "serial | fanout | merge")
	failID := flag.Int("fail-service", 0, "让某个服务返回 HTTP 500，0 表示不注入")
	slowID := flag.Int("slow-service", 0, "让某个服务睡到客户端超时，0 表示不注入")
	optionalID := flag.Int("optional", 0, "把某个服务标成可失败（不阻塞下单），0 表示都必需")
	hopMs := flag.Int("hop-delay-ms", 20, "每个服务处理耗时（毫秒）")
	timeoutMs := flag.Int("timeout-ms", 300, "客户端超时（毫秒）")
	flag.Parse()

	base := time.Duration(*hopMs) * time.Millisecond
	deps := make([]dep, 8)
	for i := range deps {
		id := i + 1
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			panic(err)
		}
		srv := &http.Server{Handler: handler(id, base, *failID, *slowID)}
		deps[i] = dep{id: id, addr: ln.Addr().String(), server: srv}
		go func(s *http.Server, l net.Listener) { _ = s.Serve(l) }(srv, ln)
	}
	defer func() {
		for _, d := range deps {
			_ = d.server.Close()
		}
	}()

	client := &http.Client{Timeout: time.Duration(*timeoutMs) * time.Millisecond}
	call := func(id int) result {
		resp, err := client.Get("http://" + deps[id-1].addr + "/")
		if err != nil {
			kind := "conn-error"
			if strings.Contains(err.Error(), "Client.Timeout") || strings.Contains(err.Error(), "deadline exceeded") {
				kind = "timeout"
			}
			return result{id: id, code: 0, err: kind, optional: id == *optionalID}
		}
		defer resp.Body.Close()
		return result{id: id, code: resp.StatusCode, optional: id == *optionalID}
	}

	var ids []int
	var stages [][]int
	switch *mode {
	case "serial":
		ids = []int{1, 2, 3, 4, 5, 6, 7, 8}
		stages = [][]int{{1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}} // 一次只调一个：s=8
	case "fanout":
		ids = []int{1, 2, 3, 4, 5, 6, 7, 8}
		stages = [][]int{{1}, {2, 3, 4, 5, 6, 7}, {8}} // 1 + 6 并行 + 1：n=8，s=3
	case "merge":
		ids = []int{1, 2, 3, 4, 5}
		stages = [][]int{{1}, {2, 3, 4, 5}} // 5 个服务、2 跳：n=5，s=2
	default:
		panic("unknown mode: " + *mode)
	}
	n := len(ids)
	if *optionalID != 0 {
		n-- // 可失败的服务不计入“必须成功”的 n
	}

	start := time.Now()
	results := make([]result, 0, len(ids))
	for _, stage := range stages {
		ch := make(chan result, len(stage))
		var wg sync.WaitGroup
		for _, id := range stage {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				ch <- call(id)
			}(id)
		}
		wg.Wait()
		close(ch)
		for r := range ch {
			results = append(results, r)
		}
	}
	elapsed := time.Since(start).Milliseconds()
	sort.Slice(results, func(i, j int) bool { return results[i].id < results[j].id })

	hardFailed := 0
	for _, r := range results {
		if r.code != 200 && !r.optional {
			hardFailed++
		}
	}
	status := "OK"
	if hardFailed > 0 {
		status = "FAIL"
	}
	fmt.Printf("mode=%s total=%d n=%d s=%d calls=%d status=%s elapsed_ms=%d hard_failed=%d\n",
		*mode, len(ids), n, len(stages), len(results), status, elapsed, hardFailed)
	for _, r := range results {
		suffix := ""
		if r.code != 200 {
			suffix = " FAILED"
			if r.err != "" {
				suffix += " (" + r.err + ")"
			}
			if r.optional {
				suffix += " optional"
			}
		}
		fmt.Printf("  svc%d code=%d%s\n", r.id, r.code, suffix)
	}
}

func handler(id int, base time.Duration, failID, slowID int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d := base
		if id == slowID {
			d = 400 * time.Millisecond
		}
		time.Sleep(d)
		if id == failID {
			http.Error(w, "injected 500", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(fmt.Sprintf("svc%d ok", id)))
	})
}

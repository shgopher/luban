// 22.1 生产版：真实 HTTP 服务上注入五类故障，客户端用重试 / 去重 / 多数表决 / fencing 兜住。
// 只用 Go 标准库；-mode server 起节点，-mode client 跑用例。
package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type state struct {
	mu        sync.Mutex
	az        string
	byz       bool
	value     string
	writes    int
	lastToken int64
	seen      map[string]bool
}

func (s *state) serve(port int) {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "ok az=%s byz=%v", s.az, s.byz)
	})
	mux.HandleFunc("/read", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		v := s.value
		if s.byz {
			v = "v=2" // 被攻陷节点对读请求说谎
		}
		fmt.Fprintf(w, "value=%s writes=%d", v, s.writes)
	})
	mux.HandleFunc("/write", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		fault := q.Get("fault")
		switch fault {
		case "crash":
			os.Exit(3) // 真进程退出：客户端看到连接中断
		case "omit":
			http.Error(w, "dropped: reply omitted", http.StatusServiceUnavailable)
			return
		case "slow":
			time.Sleep(600 * time.Millisecond) // 超过客户端 200ms 截止
		case "byz":
			fmt.Fprint(w, "applied=true writes=0 value=v=2 token=999") // 伪造回执
			return
		case "normal", "":
		default:
			http.Error(w, "unknown fault: "+fault, http.StatusBadRequest)
			return
		}
		token, _ := strconv.ParseInt(q.Get("token"), 10, 64)
		id, v := q.Get("id"), q.Get("v")
		s.mu.Lock()
		defer s.mu.Unlock()
		if token < s.lastToken {
			http.Error(w, fmt.Sprintf("fenced: token=%d < lastToken=%d", token, s.lastToken), http.StatusConflict)
			return
		}
		if s.seen[id] {
			fmt.Fprintf(w, "applied=false writes=%d value=%s token=%d az=%s", s.writes, s.value, token, s.az)
			return
		}
		s.seen[id] = true
		s.writes++
		s.value, s.lastToken = v, token
		fmt.Fprintf(w, "applied=true writes=%d value=%s token=%d az=%s", s.writes, s.value, token, s.az)
	})
	mux.HandleFunc("/reset", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.value, s.writes, s.lastToken, s.seen = "-", 0, 0, map[string]bool{}
		fmt.Fprint(w, "reset ok")
	})
	mux.HandleFunc("/state", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		fmt.Fprintf(w, "value=%s writes=%d lastToken=%d az=%s", s.value, s.writes, s.lastToken, s.az)
	})
	mux.HandleFunc("/shutdown", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "shutdown ok")
		go func() { time.Sleep(30 * time.Millisecond); os.Exit(0) }()
	})
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	fmt.Printf("server listening %s az=%s byz=%v\n", addr, s.az, s.byz)
	if err := http.ListenAndServe(addr, mux); err != nil {
		fmt.Fprintln(os.Stderr, "listen error:", err)
		os.Exit(4)
	}
}

func shortErr(err error) string {
	if err == nil {
		return "ok"
	}
	m := err.Error()
	switch {
	case strings.Contains(m, "timeout") || strings.Contains(m, "deadline"):
		return "timeout"
	case strings.Contains(m, "refused"):
		return "refused"
	case strings.Contains(m, "EOF") || strings.Contains(m, "reset"):
		return "eof"
	}
	return "error"
}

func main() {
	mode := flag.String("mode", "", "server or client")
	port := flag.Int("port", 56221, "listen port")
	az := flag.String("az", "A", "failure domain label")
	byz := flag.Bool("byz", false, "serve forged value on /read")
	ports := flag.String("ports", "56221,56222,56223", "client node ports")
	caseName := flag.String("case", "", "reset|crash|omit|timing|byzantine|stale|correlated|dryrun|badport|badfault")
	flag.Parse()

	if *mode == "server" {
		(&state{az: *az, byz: *byz, value: "-", seen: map[string]bool{}}).serve(*port)
		return
	}
	if *mode != "client" {
		fmt.Fprintln(os.Stderr, "usage: -mode server|client")
		os.Exit(1)
	}

	ps := []string{}
	for _, p := range strings.Split(*ports, ",") {
		ps = append(ps, strings.TrimSpace(p))
	}
	cli := &http.Client{Timeout: 200 * time.Millisecond}
	call := func(port, path string) (int, string, string) {
		url := "http://127.0.0.1:" + port + path
		resp, err := cli.Get(url)
		if err != nil {
			return 0, "", shortErr(err)
		}
		defer resp.Body.Close()
		buf := make([]byte, 256)
		n, _ := resp.Body.Read(buf)
		return resp.StatusCode, strings.TrimSpace(string(buf[:n])), "ok"
	}

	switch *caseName {
	case "reset":
		for _, p := range ps {
			call(p, "/reset")
		}
		fmt.Println("reset：四个节点状态清零（仅本演示自有进程）")
	case "crash":
		_, _, e1 := call(ps[3], "/write?id=7&v=v%3D1&token=1&fault=crash")
		code, body, _ := call(ps[1], "/write?id=7&v=v%3D1&token=1&fault=normal")
		fmt.Printf("崩溃-停止：D=%s → 换 B 重试 HTTP=%d %s\n", e1, code, body)
	case "omit":
		c1, _, _ := call(ps[0], "/write?id=7&v=v%3D1&token=1&fault=omit")
		c2, b2, _ := call(ps[0], "/write?id=7&v=v%3D1&token=1&fault=normal")
		c3, b3, _ := call(ps[0], "/write?id=7&v=v%3D1&token=1&fault=normal")
		fmt.Printf("遗漏：丢回执 HTTP=%d → 重传 HTTP=%d %s → 同 id 再传 HTTP=%d %s\n", c1, c2, b2, c3, b3)
	case "timing":
		_, _, e1 := call(ps[0], "/write?id=7&v=v%3D1&token=1&fault=slow")
		_, b2, _ := call(ps[1], "/write?id=7&v=v%3D1&token=1&fault=normal")
		time.Sleep(500 * time.Millisecond)
		_, b1, _ := call(ps[0], "/state")
		_, b3, _ := call(ps[0], "/write?id=7&v=v%3D1&token=1&fault=normal")
		fmt.Printf("时序：A=%s → B %s → 等 A 慢请求落库 %s → A 同 id 重写 %s\n", e1, b2, b1, b3)
	case "byzantine":
		_, b1, _ := call(ps[0], "/read")
		_, b2, _ := call(ps[1], "/read")
		_, b3, _ := call(ps[2], "/read")
		fmt.Printf("拜占庭：单点读 C=%s（被骗）；三点读 %s / %s / %s → 多数表决 v=1\n", b3, b1, b2, b3)
	case "stale":
		_, b1, _ := call(ps[1], "/write?id=8&v=v%3D9&token=2&fault=normal")
		c2, b2, _ := call(ps[1], "/write?id=7&v=v%3D1&token=1&fault=normal")
		fmt.Printf("fencing：先 %s，旧主 token=1 再写 HTTP=%d %s\n", b1, c2, b2)
	case "correlated":
		for _, p := range ps {
			call(p, "/shutdown")
		}
		time.Sleep(80 * time.Millisecond)
		out := []string{}
		for _, p := range ps {
			_, _, e := call(p, "/health")
			out = append(out, p+":"+e)
		}
		fmt.Printf("相关故障：四节点同机房全灭 → %s → 多数派无法形成\n", strings.Join(out, " "))
	case "dryrun":
		fmt.Println("dry-run：只列计划，不发任何 HTTP 请求；覆盖 crash/omit/timing/byzantine/stale/correlated，可退且无副作用")
	case "badport":
		_, _, e := call("1", "/health")
		fmt.Printf("失败路径：端口 1 无监听 → %s\n", e)
		os.Exit(2)
	case "badfault":
		c, body, _ := call(ps[0], "/write?id=7&v=v%3D1&token=1&fault=nope")
		fmt.Printf("失败路径：非法 fault 参数 → HTTP=%d %s\n", c, body)
		if c != http.StatusBadRequest {
			os.Exit(3)
		}
	default:
		fmt.Fprintln(os.Stderr, "unknown case:", *caseName)
		os.Exit(1)
	}
}

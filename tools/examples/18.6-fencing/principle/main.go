// 原理版：一个真实 HTTP 存储层如何靠 epoch 拒绝旧主写入。
// 三个场景用同一组时间线：旧主 A token=1 写 t=1..13；新主 B 从 t=11 起写；重叠 3 秒。
package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type store struct {
	fencing bool
	epochFile string
	logFile   string
}

func (s *store) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/promote":
		// 提升时先 bump 存储层 epoch：这是 fencing 生效的前提。
		if err := os.WriteFile(s.epochFile, []byte("2\n"), 0644); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		fmt.Fprint(w, "epoch=2")
	case "/write":
		token, _ := strconv.Atoi(r.URL.Query().Get("token"))
		key := r.URL.Query().Get("key")
		raw, err := os.ReadFile(s.epochFile)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		epoch, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
		if s.fencing && token < epoch {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, "stale owner")
			return
		}
		f, err := os.OpenFile(s.logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		fmt.Fprintln(f, key)
		f.Close()
		fmt.Fprint(w, "accepted")
	default:
		http.NotFound(w, r)
	}
}

func call(url, key string, token int) (int, string) {
	resp, err := http.Get(fmt.Sprintf("%s/write?key=%s&token=%d", url, key, token))
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func promote(url string) {
	resp, err := http.Get(url + "/promote")
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
}

func run(name string, fencing bool, bumpAt int) {
	dir, err := os.MkdirTemp("", "luban186-")
	if err != nil {
		panic(err)
	}
	s := &store{fencing: fencing, epochFile: filepath.Join(dir, "epoch"), logFile: filepath.Join(dir, "ledger.txt")}
	os.WriteFile(s.epochFile, []byte("1\n"), 0644)
	srv := httptest.NewServer(s)
	defer srv.Close()

	acceptedA, rejectedA := 0, 0
	for t := 1; t <= 20; t++ {
		if t == bumpAt {
			promote(srv.URL)
		}
		if t >= 11 {
			call(srv.URL, fmt.Sprintf("k_%d", t), 2) // 新主 B：token=2
		}
		if t <= 13 { // 旧主 A：业务连接没断，token 仍是 1
			code, _ := call(s.callURL(), fmt.Sprintf("k_%d", t), 1)
			if code == 200 {
				accepted++
			} else {
				rejected++
			}
		}
	}
	raw, _ := os.ReadFile(s.logFile)
	seen, dup := map[string]int{}, map[string]bool{}
	var keys []string
	for _, k := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if k == "" {
			continue
		}
		seen[k]++
		if seen[k] == 2 && k >= "k_11" {
			dup[k] = true
			keys = append(keys, k)
		}
	}
	dupKeys := strings.Join(keys, ",")
	if dupKeys == "" {
		dupKeys = "—"
	}
	fmt.Printf("%-30s %6d %6d %6d %8d %-16s %6d 元\n", name, 13, accepted, rejected, len(keys), dupKeys, len(keys)*100)
}

func (s *store) callURL() string { return srvURL }

var srvURL string

func main() {
	fmt.Println("实现                            旧主写请求  被接受  被拒  重复写次数  重复的 key        重复入账")
	for _, tc := range []struct {
		name string
		fencing bool
		bumpAt int
	}{
		{"无 fencing（到达即接受）", false, 11},
		{"有 fencing（先 +token 再提升）", true, 11},
		{"有 fencing（顺序写反：先提升）", true, 12},
	} {
		// 每个场景独立起服务；srvURL 由 runOne 设置。
		runScenario(tc.name, tc.fencing, tc.bumpAt)
	}
	fmt.Println("\n校验：重叠窗口 = 13 - 11 + 1 = 3 秒；无 fencing 的重复写应等于 3")
}

func runScenario(name string, fencing bool, bumpAt int) {
	dir, _ := os.MkdirTemp("", "luban186-")
	srv := &store{fencing: fencing, epochFile: filepath.Join(dir, "epoch"), logFile: filepath.Join(dir, "ledger")}
	os.WriteFile(srv.epochFile, []byte("1\n"), 0644)
	ts := httptest.NewServer(srv)
	defer ts.Close()
	srvURL = ts.URL
	accepted, rejected, dup := 0, 0, 0
	keys := []string{}
	seenNew := map[string]bool{}
	for t := 1; t <= 20; t++ {
		if t == bumpAt {
			promote(ts.URL)
		}
		if t >= 11 {
			key := fmt.Sprintf("k_%d", t)
			seenNew[key] = true
			call(ts.URL, key, 2)
		}
		if t <= 13 {
			key := fmt.Sprintf("k_%d", t)
			code, _ := call(ts.URL, key, 1)
			if code == 200 {
				accepted++
				if seenNew[key] {
					dup++
					keys = append(keys, key)
				}
			} else {
				rejected++
			}
		}
	}
	ks := strings.Join(keys, ",")
	if ks == "" {
		ks = "—"
	}
	fmt.Printf("%-30s %6d %6d %6d %8d %-16s %6d 元\n", name, 13, accepted, rejected, dup, ks, dup*100)
}

// 原理版：一个真实 HTTP 存储层如何靠 epoch 拒绝旧主写入。
// 三个场景用同一组时间线：旧主 A（token=1）在 t=1..13 每秒写一笔；
// 新主 B（token=2）从 t=11 起写同一批 key；重叠 3 秒。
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
	fencing   bool
	epochFile string
	logFile   string
}

func (s *store) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/promote":
		// 先 bump 存储层 epoch，再让新主获得写权限：顺序反了就会漏一笔。
		if err := os.WriteFile(s.epochFile, []byte("2\n"), 0644); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		fmt.Fprint(w, "epoch=2")
	case "/write":
		token, _ := strconv.Atoi(r.URL.Query().Get("token"))
		key := r.URL.Query().Get("key")
		raw, err := os.ReadFile(s.epochFile) // epoch 存在文件里，不是进程内存
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		epoch, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
		if s.fencing && token < epoch {
			w.WriteHeader(http.StatusForbidden) // 存储层拒绝旧主，不依赖旧主配合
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

func call(url, key string, token int) int {
	resp, err := http.Get(fmt.Sprintf("%s/write?key=%s&token=%d", url, key, token))
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func bump(url string) {
	resp, err := http.Get(url + "/promote")
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
}

func width(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x2E80 && r <= 0xFFEF {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func pad(s string, n int) string {
	return s + strings.Repeat(" ", n-width(s))
}

func row(cells []string, widths []int) {
	parts := make([]string, len(cells))
	for i, c := range cells {
		parts[i] = pad(c, widths[i])
	}
	fmt.Println(strings.Join(parts, "  "))
}

func run(name string, fencing bool, bumpAt, aStop int) {
	dir, err := os.MkdirTemp("", "luban186-")
	if err != nil {
		panic(err)
	}
	s := &store{
		fencing:   fencing,
		epochFile: filepath.Join(dir, "epoch"),
		logFile:   filepath.Join(dir, "ledger.txt"),
	}
	os.WriteFile(s.epochFile, []byte("1\n"), 0644)
	srv := httptest.NewServer(s)
	defer srv.Close()

	accepted, rejected, dup := 0, 0, 0
	var dupKeys []string
	seenNew := map[string]bool{}
	for t := 1; t <= 20; t++ {
		if t == bumpAt {
			bump(srv.URL)
		}
		if t >= 11 { // 新主从 t=11 开始写
			key := fmt.Sprintf("k_%d", t)
			seenNew[key] = true
			call(srv.URL, key, 2)
		}
		if t <= aStop { // 旧主的本地租约检查被 STW 拖到 aStop 才停写
			key := fmt.Sprintf("k_%d", t)
			code := call(srv.URL, key, 1)
			if code == http.StatusForbidden {
				rejected++
			} else {
				accepted++
				if seenNew[key] && t >= 11 {
					dup++
					dupKeys = append(dupKeys, key)
				}
			}
		}
	}

	keys := strings.Join(dupKeys, ",")
	if keys == "" {
		keys = "—"
	}
	w := []int{30, 10, 8, 6, 10, 16, 8}
	row([]string{name, fmt.Sprint(aStop), fmt.Sprint(accepted), fmt.Sprint(rejected),
		fmt.Sprint(dup), keys, fmt.Sprintf("%d 元", dup * 100)}, w)
}

func main() {
	fmt.Println("实现                            旧主写请求  被接受  被拒  重复写次数  重复的 key      重复入账")
	run("无 fencing（到达即接受）", false, 11, 13)
	run("有 fencing（先 +token 再提升）", true, 11, 13)
	run("有 fencing（顺序写反：先提升）", true, 12, 13)
	run("有 quorum（少数派 t=10 停写）", false, 11, 10)

	overlap := 13 - 11 + 1
	fmt.Printf("\n校验：重叠窗口 = 13 - 11 + 1 = %d 秒\n", overlap)
	fmt.Println("      无 fencing 的重复写应等于重叠窗口：3")
	fmt.Println("断言：无 fencing=3 次；正确 fencing=0 次；顺序写反=1 次；quorum=0 次（对照上面四行）")
}

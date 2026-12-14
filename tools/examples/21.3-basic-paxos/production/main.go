// Package main 启动三个真实 net/http acceptor，用 HTTP 往返演示 Basic Paxos：
// 阶段 1 继承已接受值、旧编号被拒、两 proposer 交替抢编号导致活锁。
// 状态写盘并在重启后读回；不连接任何外部服务，不修改调用方给定目录以外的文件。
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type state struct {
	Promised int    `json:"promised"`
	An       int    `json:"an"`
	Av       string `json:"av"`
}

type acceptor struct {
	name, addr, path string
	mu               sync.Mutex
	st               state
}

type prepareReq struct {
	N int `json:"n"`
}
type prepareResp struct {
	Name     string `json:"name"`
	OK       bool   `json:"ok"`
	Promised int    `json:"promised"`
	An       int    `json:"an"`
	Av       string `json:"av"`
}
type acceptReq struct {
	N int    `json:"n"`
	V string `json:"v"`
}
type acceptResp struct {
	Name     string `json:"name"`
	OK       bool   `json:"ok"`
	Promised int    `json:"promised"`
}

var client = &http.Client{Timeout: 3 * time.Second}

func loadState(path string) (state, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return state{}, nil
		}
		return state{}, err
	}
	var st state
	if err := json.Unmarshal(b, &st); err != nil {
		return state{}, err
	}
	return st, nil
}

func (a *acceptor) save() error {
	b, err := json.Marshal(a.st)
	if err != nil {
		return err
	}
	f, err := os.Create(a.path) // 只写自己的状态文件；不删除任何既有对象
	if err != nil {
		return err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil { // 持久化承诺与已接受值，重启后仍认账
		f.Close()
		return err
	}
	return f.Close()
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (a *acceptor) handlePrepare(w http.ResponseWriter, r *http.Request) {
	var req prepareReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "bad json"})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	resp := prepareResp{Name: a.name, Promised: a.st.Promised, An: a.st.An, Av: a.st.Av}
	if req.N > a.st.Promised {
		a.st.Promised = req.N
		if err := a.save(); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		resp.OK, resp.Promised = true, a.st.Promised
		writeJSON(w, 200, resp)
		return
	}
	writeJSON(w, 409, resp) // n <= promised：旧编号，拒绝
}

func (a *acceptor) handleAccept(w http.ResponseWriter, r *http.Request) {
	var req acceptReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "bad json"})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	resp := acceptResp{Name: a.name, Promised: a.st.Promised}
	if req.N >= a.st.Promised { // 注意是 >=：同一编号必须能再次被接受
		a.st.Promised, a.st.An, a.st.Av = req.N, req.N, req.V
		if err := a.save(); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		resp.OK, resp.Promised = true, a.st.Promised
		writeJSON(w, 200, resp)
		return
	}
	writeJSON(w, 409, resp)
}

func (a *acceptor) handleState(w http.ResponseWriter, _ *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	writeJSON(w, 200, map[string]any{
		"name": a.name, "promised": a.st.Promised, "an": a.st.An, "av": a.st.Av,
	})
}

func startCluster(base int, dir string) ([]*acceptor, []*http.Server, error) {
	names := []string{"A", "B", "C"}
	as, srvs := []*acceptor{}, []*http.Server{}
	for i, name := range names {
		addr := fmt.Sprintf("127.0.0.1:%d", base+i)
		path := filepath.Join(dir, "acceptor-"+name+".json")
		st, err := loadState(path)
		if err != nil {
			closeAll(srvs)
			return nil, nil, err
		}
		a := &acceptor{name: name, addr: addr, path: path, st: st}
		mux := http.NewServeMux()
		mux.HandleFunc("/prepare", a.handlePrepare)
		mux.HandleFunc("/accept", a.handleAccept)
		mux.HandleFunc("/state", a.handleState)
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			closeAll(srvs)
			return nil, nil, fmt.Errorf("端口 %s 被占用：%w", addr, err)
		}
		srv := &http.Server{Handler: mux, ReadHeaderTimeout: 2 * time.Second}
		srvs = append(srvs, srv)
		as = append(as, a)
		go func(s *http.Server, l net.Listener) { _ = s.Serve(l) }(srv, ln)
	}
	return as, srvs, nil
}

func closeAll(srvs []*http.Server) {
	for _, s := range srvs {
		_ = s.Close()
	}
}

func postJSON(url string, req any, out any) (int, error) {
	b, err := json.Marshal(req)
	if err != nil {
		return 0, err
	}
	r, err := http.NewRequest("POST", url, bytes.NewReader(b))
	if err != nil {
		return 0, err
	}
	r.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(r)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return resp.StatusCode, err
	}
	return resp.StatusCode, nil
}

func getState(a *acceptor) (map[string]any, int, error) {
	resp, err := client.Get("http://" + a.addr + "/state")
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, resp.StatusCode, err
	}
	return out, resp.StatusCode, nil
}

type proposer struct {
	as []*acceptor
}

func (p *proposer) prepare(n int) (int, int, string, string) {
	promises, bestN, bestV := 0, 0, ""
	rejects := []string{}
	for _, a := range p.as {
		var resp prepareResp
		code, err := postJSON("http://"+a.addr+"/prepare", prepareReq{N: n}, &resp)
		if err != nil {
			rejects = append(rejects, fmt.Sprintf("%s=ERR(%v)", a.name, err))
			continue
		}
		if code == 200 && resp.OK {
			promises++
			if resp.An > bestN {
				bestN, bestV = resp.An, resp.Av
			}
			continue
		}
		rejects = append(rejects, fmt.Sprintf("%s=%d(promised=%d)", a.name, code, resp.Promised))
	}
	return promises, bestN, bestV, strings.Join(rejects, " ")
}

func (p *proposer) accept(n int, v string) (int, string) {
	acc, chosen := 0, false
	rejects := []string{}
	for _, a := range p.as {
		var resp acceptResp
		code, err := postJSON("http://"+a.addr+"/accept", acceptReq{N: n, V: v}, &resp)
		if err != nil {
			rejects = append(rejects, fmt.Sprintf("%s=ERR(%v)", a.name, err))
			continue
		}
		if code == 200 && resp.OK {
			acc++
			continue
		}
		rejects = append(rejects, fmt.Sprintf("%s=%d(promised=%d)", a.name, code, resp.Promised))
	}
	chosen = acc >= len(p.as)/2+1
	return acc, fmt.Sprintf("接受=%d/3 chosen=%v", acc, chosen)
}

func printStates(p *proposer, label string) {
	fmt.Printf("  %s：\n", label)
	for _, a := range p.as {
		st, code, err := getState(a)
		if err != nil {
			fmt.Printf("    %s HTTP ERR %v\n", a.name, err)
			continue
		}
		fmt.Printf("    %s HTTP %d promised=%v an=%v av=%q\n", a.name, code, st["promised"], st["an"], st["av"])
	}
}

func run() int {
	mode := flag.String("mode", "inherit", "inherit / stale / duel / dry-run")
	base := flag.Int("base-port", 58201, "三个 acceptor 的起始端口")
	dir := flag.String("data-dir", "", "状态文件目录（每个模式传一个空目录）")
	flag.Parse()

	if *mode == "dry-run" {
		fmt.Println("模式=dry-run：不监听端口、不写状态文件（可退）")
		fmt.Println("  P1 prepare(1) → P1 accept(1,A) → P2 prepare(2) 继承 A → P2 accept(2,A)")
		fmt.Println("  stale：prepare(1)/accept(1,B) 均被 promised=2 拒绝")
		fmt.Println("  duel：每次 accept 前都有更高编号 prepare 插入，chosen=false")
		return 0
	}
	if *dir == "" {
		fmt.Fprintln(os.Stderr, "缺少 -data-dir：请给本次运行传一个独立目录，避免沿用上次状态")
		return 2
	}
	if err := os.MkdirAll(*dir, 0755); err != nil {
		fmt.Fprintln(os.Stderr, "创建数据目录失败：", err)
		return 2
	}

	as, srvs, err := startCluster(*base, *dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer closeAll(srvs)
	p := &proposer{as: as}
	fmt.Printf("模式=%s 端口=%d-%d 多数派=2/3 状态=磁盘持久化\n", *mode, *base, *base+2)

	switch *mode {
	case "inherit":
		n, an, av, _ := p.prepare(1)
		fmt.Printf("  P1 prepare(n=1)：承诺=%d/3 继承(an=%d av=%q)\n", n, an, av)
		acc, summary := p.accept(1, "A")
		fmt.Printf("  P1 accept(n=1 v=A)：%s\n", summary)
		if acc < 2 {
			fmt.Println("  未达多数派，不选定")
			return 3
		}
		n, an, av, _ = p.prepare(2)
		actual := "B"
		if an > 0 {
			actual = av
		}
		fmt.Printf("  P2 prepare(n=2)：承诺=%d/3 继承(an=%d av=%q) → 实际提案=%q\n", n, an, av, actual)
		acc, summary = p.accept(2, actual)
		fmt.Printf("  P2 accept(n=2 v=%s)：%s\n", actual, summary)
		printStates(p, "三个 acceptor 当前状态")
		closeAll(srvs)
		time.Sleep(100 * time.Millisecond)
		as2, srvs2, err := startCluster(*base, *dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		srvs = srvs2
		p = &proposer{as: as2}
		printStates(p, "进程重启后从磁盘读回状态")
		return 0

	case "stale":
		p.prepare(2)
		p.accept(2, "A")
		fmt.Println("  已用 n=2 选定 A")
		n, _, _, rej := p.prepare(1)
		fmt.Printf("  P2 prepare(n=1)：承诺=%d/3，拒绝明细：%s\n", n, rej)
		_, summary := p.accept(1, "B")
		fmt.Printf("  P2 accept(n=1 v=B)：%s，拒绝明细：%s\n", summary, rejectsOf(p, 1))
		printStates(p, "旧编号没有覆盖已选定值")
		return 0

	case "duel":
		steps := []struct {
			who, kind string
			n         int
			v         string
		}{
			{"P1", "prepare", 2, ""},
			{"P2", "prepare", 3, ""},
			{"P1", "accept", 2, "X"},
			{"P1", "prepare", 4, ""},
			{"P2", "accept", 3, "Y"},
			{"P2", "prepare", 5, ""},
			{"P1", "accept", 4, "X"},
		}
		anyChosen := false
		for _, s := range steps {
			if s.kind == "prepare" {
				n, an, av, rej := p.prepare(s.n)
				fmt.Printf("  %s prepare(n=%d)：承诺=%d/3 继承(an=%d av=%q)%s\n",
					s.who, s.n, n, an, av, suffix(rej))
				continue
			}
			acc, summary := p.accept(s.n, s.v)
			fmt.Printf("  %s accept(n=%d v=%s)：%s%s\n", s.who, s.n, s.v, summary, suffix(rejectsOf(p, s.n)))
			if acc >= 2 {
				anyChosen = true
			}
		}
		printStates(p, "最终状态（承诺在涨，但没有值被选定）")
		if anyChosen {
			fmt.Println("  duel 场景意外选出了值，请检查交错步骤")
			return 3
		}
		fmt.Println("  chosen=false：安全性没破，但这一轮谁也没选出来")
		return 3
	}
	fmt.Fprintln(os.Stderr, "未知 mode：", *mode)
	return 2
}

func suffix(s string) string {
	if s == "" {
		return ""
	}
	return "，拒绝：" + s
}

// rejectsOf 仅为 duel 场景复现 accept 被拒后的 promised 值；请求已在上一步发出，
// 这里再向同一 acceptor 读一次状态，只用于打印，不改变状态。
func rejectsOf(p *proposer, n int) string {
	out := []string{}
	for _, a := range p.as {
		st, _, err := getState(a)
		if err != nil {
			continue
		}
		if promised, ok := st["promised"].(float64); ok && int(promised) > n {
			out = append(out, fmt.Sprintf("%s=409(promised=%.0f)", a.name, promised))
		}
	}
	return strings.Join(out, " ")
}

func main() { os.Exit(run()) }

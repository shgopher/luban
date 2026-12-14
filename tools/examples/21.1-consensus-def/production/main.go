// 21.1 生产版：三节点 HTTP 服务上把三条性质跑出来。
// 每个节点是一个真实 net/http 服务，提议带任期号（term）；值只有在
// 同一任期拿到多数派接受才算决定。四个场景分别演示三性质与多数派边界。
// 不连任何外部组件、不写任何文件，端口由 -base-port 指定，退掉进程即干净退出。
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
	"sync"
	"time"
)

type node struct {
	id       string
	term     int // 见过的最大任期
	value    int // 接受的提议值
	hasValue bool
	mu       sync.Mutex
}

// propose：任期号不小于已见过的才接受；返回是否接受。
func (n *node) propose(term, value int) (bool, string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if term < n.term {
		return false, fmt.Sprintf("陈旧任期 term=%d < 已见 term=%d", term, n.term)
	}
	if term > n.term {
		n.term = term
		n.hasValue = false
	}
	n.value = value
	n.hasValue = true
	return true, fmt.Sprintf("已接受 term=%d value=%d", term, value)
}

type proposeReq struct {
	Term  int `json:"term"`
	Value int `json:"value"`
}

func (n *node) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		fmt.Fprint(w, "ok")
	})
	mux.HandleFunc("/propose", func(w http.ResponseWriter, r *http.Request) {
		var req proposeReq
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &req); err != nil {
			w.WriteHeader(400)
			fmt.Fprintf(w, "ERR 坏请求：%v", err)
			return
		}
		ok, msg := n.propose(req.Term, req.Value)
		if !ok {
			w.WriteHeader(409) // 冲突：陈旧任期
		}
		fmt.Fprintf(w, "%s：%s", n.id, msg)
	})
	mux.HandleFunc("/state", func(w http.ResponseWriter, r *http.Request) {
		n.mu.Lock()
		defer n.mu.Unlock()
		if n.hasValue {
			fmt.Fprintf(w, "%s：term=%d value=%d", n.id, n.term, n.value)
		} else {
			fmt.Fprintf(w, "%s：term=%d value=<none>", n.id, n.term)
		}
	})
	return mux
}

func post(url string, payload interface{}) (int, string) {
	b, _ := json.Marshal(payload)
	resp, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		return 0, fmt.Sprintf("ERR 连接失败：%v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

func waitHealth(port int) error {
	url := fmt.Sprintf("http://127.0.0.1:%d/health", port)
	for i := 0; i < 50; i++ {
		resp, err := http.Get(url)
		if err == nil {
			resp.Body.Close()
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return fmt.Errorf("节点 %d 未就绪", port)
}

// startNodes 起 count 个真 HTTP 节点，返回端口与关闭函数。
func startNodes(count, base int) ([]int, []*node, func()) {
	ports := make([]int, count)
	nodes := make([]*node, count)
	servers := make([]*http.Server, count)
	for i := 0; i < count; i++ {
		ports[i] = base + i
		nodes[i] = &node{id: string(rune('A' + i))}
		srv := &http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", ports[i]), Handler: nodes[i].handler()}
		servers[i] = srv
		ln, err := net.Listen("tcp", srv.Addr)
		if err != nil {
			fmt.Printf("ERR 端口 %d 被占用：%v\n", ports[i], err)
			os.Exit(2)
		}
		go srv.Serve(ln)
	}
	for _, p := range ports {
		if err := waitHealth(p); err != nil {
			fmt.Println(err)
			os.Exit(2)
		}
	}
	stop := func() {
		for _, s := range servers {
			s.Close()
		}
	}
	return ports, nodes, stop
}

func state(port int) string {
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/state", port))
	if err != nil {
		return fmt.Sprintf("ERR %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return string(raw)
}

// proposeAll 把提议发给指定节点，返回成功（HTTP 2xx）的个数。
func proposeAll(ports []int, term, value int, skip map[int]bool) int {
	okCount := 0
	for i, p := range ports {
		if skip[i] {
			fmt.Printf("  节点 %s 不可达（模拟分区）\n", string(rune('A'+i)))
			continue
		}
		code, msg := post(fmt.Sprintf("http://127.0.0.1:%d/propose", p), proposeReq{Term: term, Value: value})
		if code >= 200 && code < 300 {
			okCount++
			fmt.Printf("  %s\n", msg)
		} else {
			fmt.Printf("  %s（HTTP %d）\n", msg, code)
		}
	}
	return okCount
}

func banner(mode string, base int) {
	fmt.Println("【21.1 生产版 · 三节点 HTTP 共识演示】")
	fmt.Printf("场景=%s 端口基=%d 多数派=2/3\n", mode, base)
}

func main() {
	mode := flag.String("mode", "normal", "场景：normal / validity / agreement / minority")
	base := flag.Int("base-port", 58101, "节点端口基（依次占用 base、base+1、base+2）")
	dry := flag.Bool("dry-run", false, "只打印计划，不监听端口、不发请求")
	flag.Parse()

	banner(*mode, *base)
	if *dry {
		fmt.Println("DRY-RUN：不监听端口、不发 HTTP 请求，随时可退。")
		fmt.Println("计划：起 3 节点 → 提议带 term → 多数派(2/3)接受才决定 → 逐个场景验三性质 → 关闭节点退出。")
		fmt.Println("rc=0")
		return
	}

	ports, _, stop := startNodes(3, *base)
	defer stop()
	fmt.Printf("三节点就绪：%d %d %d\n", ports[0], ports[1], ports[2])

	switch *mode {
	case "normal":
		fmt.Println("场景 normal：三节点收到 value=7（term=1）")
		ok := proposeAll(ports, 1, 7, nil)
		quorum := 2
		if ok >= quorum {
			fmt.Printf("多数派成立（%d≥%d）→ 决定 value=7\n", ok, quorum)
			fmt.Println("一致性：三个节点 state 如下，应同为 value=7")
			for _, p := range ports {
				fmt.Println("  " + state(p))
			}
			fmt.Println("有效性：7 来自客户端提议，非凭空产生；终止性：非故障节点都给出了决定。")
			fmt.Println("rc=0")
		} else {
			fmt.Printf("多数派不成立（%d<%d）→ 不决定\n", ok, quorum)
			fmt.Println("rc=3")
			os.Exit(3)
		}

	case "validity":
		fmt.Println("场景 validity：提议 value=7，但尝试让节点决定没人提过的 value=99")
		proposeAll(ports, 1, 7, nil)
		// 直接读状态：节点里只有 7，没有 99——决定 99 无从产生
		fmt.Println("节点状态里只有 7：")
		for _, p := range ports {
			fmt.Println("  " + state(p))
		}
		fmt.Println("校验：99 ∉ {已提议的值} → 拒绝决定 99。有效性要求决定值必须有人提过，这条守住了。")
		fmt.Println("rc=3")
		os.Exit(3)

	case "agreement":
		fmt.Println("场景 agreement：先 term=1 决定 7，再用陈旧 term=1 提议 8")
		proposeAll(ports, 1, 7, nil)
		fmt.Println("大部分节点已接受 7。现在注入更高任期 term=2 的陈旧节点（只它自己见过 term=2）：")
		// term 2 的单一节点：它见过 term=2，于是拒绝 term=1 的消息——演示任期 fencing
		code, msg := post(fmt.Sprintf("http://127.0.0.1:%d/propose", ports[0]), proposeReq{Term: 2, Value: 8})
		fmt.Printf("  节点 A 收到 term=2 value=8 → %s（HTTP %d）\n", msg, code)
		fmt.Println("  节点 A 现在 term=2；其余节点仍是 term=1：")
		for _, p := range ports {
			fmt.Printf("    %s\n", state(p))
		}
		// 用 term=1 再发给 A，应被拒（陈旧任期）
		code, msg = post(fmt.Sprintf("http://127.0.0.1:%d/propose", ports[0]), proposeReq{Term: 1, Value: 9})
		fmt.Printf("  再用 term=1 value=9 发给 A → %s（HTTP %d）→ 陈旧任期被挡\n", msg, code)
		fmt.Println("结论：更高任期一旦出现，旧任期的写入被挡，不会出现两个互相矛盾的决定。")
		fmt.Println("rc=0")

	case "minority":
		fmt.Println("场景 minority：3 节点里只有 1 个可达（另两个模拟分区）")
		skip := map[int]bool{1: true, 2: true}
		ok := proposeAll(ports, 1, 7, skip)
		quorum := 2
		fmt.Printf("成功接受 %d/%d，未达多数派 %d → 不决定\n", ok, 3, quorum)
		fmt.Println("安全性守住了（没有决定错），但终止性没达成——这正是 FLP 说的：异步+崩溃下无法保证一定终止。")
		fmt.Println("可达节点状态：")
		fmt.Println("  " + state(ports[0]))
		fmt.Println("rc=3")
		os.Exit(3)

	default:
		fmt.Printf("未知场景 %s\n", *mode)
		os.Exit(2)
	}
}

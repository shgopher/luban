// 两个独立进程用 HTTP 头 X-Lamport-Clock 传递 Lamport 时钟。
// 构建：go build -o lamport233 main.go
// 启动：./lamport233 -id=p1 -addr=:38081 -peer=http://127.0.0.1:38082 -state=./p1.clock
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
)

var (
	id         = flag.String("id", "p1", "节点名，打印用")
	addr       = flag.String("addr", ":38081", "监听地址")
	peer       = flag.String("peer", "", "对端基址，例如 http://127.0.0.1:38082")
	statePath  = flag.String("state", "", "时钟状态文件；留空表示只放内存")
	dropHeader = flag.Bool("drop-header", false, "模拟网关吞掉 X-Lamport-Clock")
	enforce    = flag.Bool("enforce", false, "收到无时钟头的消息时返回 400")
	dryrun     = flag.Bool("dryrun", false, "只打印将要发送的时钟，不改状态")
)

type saved struct{ V uint64 `json:"v"` }

type node struct {
	mu sync.Mutex
	v  uint64
}

func (n *node) load(path string) {
	if path == "" {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return // 第一次启动，文件还不存在
	}
	var s saved
	if json.Unmarshal(b, &s) == nil {
		n.v = s.V
	}
}

func (n *node) persist() {
	if *statePath == "" {
		return
	}
	b, _ := json.Marshal(saved{n.v})
	_ = os.WriteFile(*statePath, b, 0644)
}

func (n *node) tick() uint64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.v++
	n.persist()
	return n.v
}

func (n *node) recv(remote uint64) uint64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	if remote > n.v {
		n.v = remote
	}
	n.v++
	n.persist()
	return n.v
}

func (n *node) peek() uint64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.v
}

func main() {
	flag.Parse()
	nd := &node{}
	nd.load(*statePath)
	fmt.Printf("start id=%s addr=%s state=%s enforce=%v drop-header=%v dryrun=%v\n",
		*id, *addr, *statePath, *enforce, *dropHeader, *dryrun)

	http.HandleFunc("/local", func(w http.ResponseWriter, r *http.Request) {
		event := r.URL.Query().Get("event")
		v := nd.tick()
		fmt.Printf("event=%s/%s clock=%d\n", *id, event, v)
		fmt.Fprintf(w, "ok id=%s event=%s clock=%d\n", *id, event, v)
	})

	http.HandleFunc("/send", func(w http.ResponseWriter, r *http.Request) {
		event := r.URL.Query().Get("event")
		peerEvent := r.URL.Query().Get("peer_event")
		would := nd.peek() + 1
		if *dryrun {
			fmt.Printf("dryrun send=%s/%s would_clock=%d header=%d peer=%s\n",
				*id, event, would, would, *peer)
			fmt.Fprintf(w, "dryrun ok would_clock=%d\n", would)
			return
		}
		sendV := nd.tick()
		header := strconv.FormatUint(sendV, 10)
		if *dropHeader {
			header = ""
		}
		fmt.Printf("event=%s/%s clock=%d send_header=%s\n", *id, event, sendV, headerText(header))
		target := strings.TrimRight(*peer, "/") + "/recv?event=" + url.QueryEscape(peerEvent)
		req, err := http.NewRequest(http.MethodPost, target, strings.NewReader("{}"))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if header != "" {
			req.Header.Set("X-Lamport-Clock", header)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			fmt.Printf("peer_error=%v\n", err)
			http.Error(w, err.Error(), 502)
			return
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("peer_response status=%d body=%s\n", resp.StatusCode, strings.TrimSpace(string(body)))
		fmt.Fprintf(w, "ok id=%s send_clock=%d peer_status=%d\n", *id, sendV, resp.StatusCode)
	})

	http.HandleFunc("/recv", func(w http.ResponseWriter, r *http.Request) {
		event := r.URL.Query().Get("event")
		raw := r.Header.Get("X-Lamport-Clock")
		if raw == "" {
			if *enforce {
				fmt.Printf("event=%s/%s header=missing status=400 rejected\n", *id, event)
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, "error=missing X-Lamport-Clock header")
				return
			}
			v := nd.recv(0) // 没收到因果时间戳，只能按本地 +1 走
			fmt.Printf("event=%s/%s header=missing clock=%d violation=1 causality=broken\n", *id, event, v)
			fmt.Fprintf(w, "ok id=%s event=%s clock=%d violation=1\n", *id, event, v)
			return
		}
		remote, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			fmt.Printf("event=%s/%s header=%s status=400 invalid\n", *id, event, raw)
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, "error=invalid X-Lamport-Clock header")
			return
		}
		v := nd.recv(remote)
		fmt.Printf("event=%s/%s header=%d clock=%d violation=0 causality=ok\n", *id, event, remote, v)
		fmt.Fprintf(w, "ok id=%s event=%s clock=%d\n", *id, event, v)
	})

	http.HandleFunc("/clock", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "id=%s clock=%d\n", *id, nd.peek())
	})

	if err := http.ListenAndServe(*addr, nil); err != nil {
		fmt.Printf("listen_error=%v\n", err)
		os.Exit(1)
	}
}

func headerText(s string) string {
	if s == "" {
		return "<missing>"
	}
	return s
}

// 12.3 两层调度 · 生产版：allocator / framework 的 offer 协议服务
//
// 用真实 HTTP 服务复刻 Mesos offer 的 allocate → accept/decline → expire 语义。
// 逻辑时钟由 POST /tick 显式推进，不依赖 wall-clock，因此两端回显逐字一致。
// 真实 Mesos 集群还依赖 ZooKeeper + master + agent，本服务只覆盖 offer 协议层，
// 集群部署那部分条件不足，正文标"未验证"，不编数字。
package main

import (
	"fmt"
	"net/http"
	"os"
	"sync"
)

type offer struct {
	id         int
	cores      int
	expireTick int
	state      string // OFFERED / ACCEPTED / DECLINED / EXPIRED
}

var (
	mu     sync.Mutex
	offers = map[int]*offer{}
	nextID = 1
	tick   = 0
	seq    = 0
)

func fail(w http.ResponseWriter, code int, msg string) {
	w.WriteHeader(code)
	fmt.Fprintf(w, "ERR %d %s\n", code, msg)
}

func parseID(r *http.Request) int {
	id := 0
	fmt.Sscanf(r.URL.Query().Get("id"), "%d", &id)
	return id
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "18093"
	}
	mux := http.NewServeMux()

	// allocator：把资源切成 offer，ttl 个 tick 后过期
	mux.HandleFunc("/allocate", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		cores, ttl := 8, 2
		fmt.Sscanf(r.URL.Query().Get("cores"), "%d", &cores)
		fmt.Sscanf(r.URL.Query().Get("ttl"), "%d", &ttl)
		o := &offer{id: nextID, cores: cores, expireTick: tick + ttl, state: "OFFERED"}
		offers[nextID] = o
		nextID++
		seq++
		fmt.Fprintf(w, "ALLOC id=%d cores=%d expire_tick=%d state=%s\n", o.id, o.cores, o.expireTick, o.state)
	})

	// 推进逻辑时钟，顺带把超时的 OFFERED 标记为 EXPIRED
	mux.HandleFunc("/tick", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		tick++
		expired := 0
		for _, o := range offers {
			if o.state == "OFFERED" && tick > o.expireTick {
				o.state = "EXPIRED"
				expired++
			}
		}
		fmt.Fprintf(w, "TICK tick=%d expired_now=%d\n", tick, expired)
	})

	// framework 接受 offer：过期 410 / 状态冲突 409 / 不存在 404
	mux.HandleFunc("/accept", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		id := parseID(r)
		o, ok := offers[id]
		if !ok {
			fail(w, 404, "offer not found")
			return
		}
		if o.state == "EXPIRED" || tick > o.expireTick {
			o.state = "EXPIRED"
			fail(w, 410, "offer expired")
			return
		}
		if o.state == "ACCEPTED" {
			fail(w, 409, "offer already accepted")
			return
		}
		if o.state == "DECLINED" {
			fail(w, 409, "offer already declined")
			return
		}
		o.state = "ACCEPTED"
		fmt.Fprintf(w, "ACCEPT id=%d cores=%d state=%s\n", o.id, o.cores, o.state)
	})

	// framework 拒绝 offer：立即归还，可被下一轮重新分配
	mux.HandleFunc("/decline", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		id := parseID(r)
		o, ok := offers[id]
		if !ok {
			fail(w, 404, "offer not found")
			return
		}
		if o.state == "ACCEPTED" {
			fail(w, 409, "offer already accepted")
			return
		}
		if o.state == "EXPIRED" {
			fail(w, 410, "offer expired")
			return
		}
		o.state = "DECLINED"
		fmt.Fprintf(w, "DECLINE id=%d cores=%d state=%s\n", o.id, o.cores, o.state)
	})

	// 账本：一眼看清 offer 的最终去向
	mux.HandleFunc("/ledger", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		a, d, e, off := 0, 0, 0, 0
		for _, o := range offers {
			switch o.state {
			case "ACCEPTED":
				a++
			case "DECLINED":
				d++
			case "EXPIRED":
				e++
			case "OFFERED":
				off++
			}
		}
		fmt.Fprintf(w, "LEDGER allocated=%d accepted=%d declined=%d expired=%d offered=%d tick=%d\n",
			seq, a, d, e, off, tick)
	})

	fmt.Printf("master listening on 127.0.0.1:%s\n", port)
	if err := http.ListenAndServe("127.0.0.1:"+port, mux); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

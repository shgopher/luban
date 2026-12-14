// 21.13 生产版：四个真 HTTP 进程跑 PBFT 的关键路径。
// 这是可复跑的关键路径骨架，不是完整 PBFT 库：持久化 checkpoint、密钥轮换、重传与流控未实现；
// 但 pre-prepare / prepare / commit / view-change 的证据门槛和拒绝路径都是真代码、真 HTTP、真回显。
package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	nodes  = 4
	f      = 1
	quorum = 2*f + 1
)

type Node struct {
	id       int
	portBase int
	view     int
	key      []byte
	hi       int
	mu       sync.Mutex
	pre      map[string]string
	prepares map[string]map[int]string
	commits  map[string]map[int]string
	preSent  map[string]bool
	comSent  map[string]bool
	executed map[string]string
	conflict map[string]bool
	client   *http.Client
}

type msg struct {
	From   int    `json:"from"`
	View   int    `json:"view"`
	Seq    int    `json:"seq"`
	Digest string `json:"digest"`
	Req    string `json:"req,omitempty"`
	Sig    string `json:"sig"`
}

type reply struct {
	OK      bool   `json:"ok"`
	Node    int    `json:"node"`
	View    int    `json:"view"`
	Seq     int    `json:"seq"`
	Digest  string `json:"digest,omitempty"`
	State   string `json:"state"`
	Message string `json:"message,omitempty"`
}

type viewChange struct {
	NewView  int   `json:"new_view"`
	Sources  []int `json:"sources"`
	Evidence []struct {
		Node   int    `json:"node"`
		Seq    int    `json:"seq"`
		Digest string `json:"digest"`
	} `json:"evidence"`
}

type newView struct {
	NewView int            `json:"new_view"`
	Entries map[int]string `json:"entries"`
}

func envInt(k string, d int) int {
	v := os.Getenv(k)
	if v == "" {
		return d
	}
	x, err := strconv.Atoi(v)
	if err != nil {
		log.Fatalf("bad %s=%s", k, v)
	}
	return x
}

func sign(key []byte, from, view, seq int, digest string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(fmt.Sprintf("%d|%d|%d|%s", from, view, seq, digest)))
	return hex.EncodeToString(m.Sum(nil))
}

func digest(req string) string {
	h := sha256.Sum256([]byte(req))
	return hex.EncodeToString(h[:4])
}

func stateKey(view, seq int) string { return fmt.Sprintf("%d:%d", view, seq) }

func writeJSON(w http.ResponseWriter, code int, r reply) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(r)
}

func postJSON(c *http.Client, url string, body any) (int, []byte, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return 0, nil, err
	}
	resp, err := c.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	return resp.StatusCode, raw, err
}

func getJSON(c *http.Client, url string) (int, []byte, error) {
	resp, err := c.Get(url)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	return resp.StatusCode, raw, err
}

func printHTTP(label string, code int, raw []byte, err error) {
	if err != nil {
		fmt.Printf("%s -> ERROR %v\n", label, err)
		return
	}
	fmt.Printf("%s -> HTTP %d %s\n", label, code, strings.TrimSpace(string(raw)))
}

func newNode(id, portBase int, key []byte) *Node {
	return &Node{
		id: id, portBase: portBase, view: envInt("VIEW", 1), key: key, hi: envInt("WATERMARK_HI", 200),
		pre: map[string]string{}, prepares: map[string]map[int]string{}, commits: map[string]map[int]string{},
		preSent: map[string]bool{}, comSent: map[string]bool{}, executed: map[string]string{}, conflict: map[string]bool{},
		client: &http.Client{Timeout: 2 * time.Second},
	}
}

func (nd *Node) url(id int, path string) string {
	return fmt.Sprintf("http://127.0.0.1:%d%s", nd.portBase+id, path)
}

func (nd *Node) verify(m msg) bool {
	want := sign(nd.key, m.From, m.View, m.Seq, m.Digest)
	return hmac.Equal([]byte(m.Sig), []byte(want))
}

func (nd *Node) broadcast(path string, m msg) {
	for id := 0; id < nodes; id++ {
		if id == nd.id {
			continue
		}
		cp := m
		cp.From = nd.id
		cp.Sig = sign(nd.key, cp.From, cp.View, cp.Seq, cp.Digest)
		code, raw, err := postJSON(nd.client, nd.url(id, path), cp)
		if err != nil || code >= 400 {
			log.Printf("node %d -> %d %s: HTTP %d %s %v", nd.id, id, path, code, strings.TrimSpace(string(raw)), err)
		}
	}
}

// prePrepare 把 (view,seq) 绑定到一个摘要；同键第二个摘要即判主 equivocation。
func (nd *Node) prePrepare(m msg) (int, reply) {
	nd.mu.Lock()
	if !nd.verify(m) {
		nd.mu.Unlock()
		return 401, reply{Node: nd.id, State: "rejected", Message: "bad HMAC"}
	}
	if m.View != nd.view {
		nd.mu.Unlock()
		return 409, reply{Node: nd.id, View: nd.view, State: "rejected", Message: "stale view"}
	}
	if m.Seq < 1 || m.Seq > nd.hi {
		nd.mu.Unlock()
		return 400, reply{Node: nd.id, State: "rejected", Message: "seq outside watermark"}
	}
	key := stateKey(m.View, m.Seq)
	if old, ok := nd.pre[key]; ok && old != m.Digest {
		nd.conflict[key] = true
		nd.mu.Unlock()
		return 409, reply{Node: nd.id, View: nd.view, Seq: m.Seq, State: "conflict", Message: "two digests for one (v,seq)"}
	}
	nd.pre[key] = m.Digest
	sendPrepare := false
	sendCommit := false
	if !nd.preSent[key] {
		nd.preSent[key] = true
		if nd.prepares[key] == nil {
			nd.prepares[key] = map[int]string{}
		}
		nd.prepares[key][nd.id] = m.Digest
		sendPrepare = true
	}
	// 自己的 pre-prepare 可能晚于别人广播来的 prepare，落地后必须重算门槛。
	if len(nd.prepares[key]) >= quorum && !nd.comSent[key] {
		nd.comSent[key] = true
		if nd.commits[key] == nil {
			nd.commits[key] = map[int]string{}
		}
		nd.commits[key][nd.id] = m.Digest
		sendCommit = true
	}
	nd.mu.Unlock()
	if sendPrepare {
		nd.broadcast("/internal/prepare", m)
	}
	if sendCommit {
		nd.broadcast("/internal/commit", m)
	}
	return 200, reply{OK: true, Node: nd.id, View: nd.view, Seq: m.Seq, Digest: m.Digest, State: "pre-prepared"}
}

// prepare 收到别副本的 prepare；冲突摘要直接拒绝，凑够 2f+1 才广播 commit。
func (nd *Node) prepare(m msg) (int, reply) {
	nd.mu.Lock()
	if !nd.verify(m) {
		nd.mu.Unlock()
		return 401, reply{Node: nd.id, State: "rejected", Message: "bad HMAC"}
	}
	key := stateKey(m.View, m.Seq)
	for _, d := range nd.prepares[key] {
		if d != m.Digest {
			nd.conflict[key] = true
			nd.mu.Unlock()
			return 409, reply{Node: nd.id, View: nd.view, Seq: m.Seq, State: "conflict", Message: "equivocation detected"}
		}
	}
	if nd.prepares[key] == nil {
		nd.prepares[key] = map[int]string{}
	}
	nd.prepares[key][m.From] = m.Digest
	count := len(nd.prepares[key])
	send := count >= quorum && !nd.comSent[key]
	if send {
		nd.comSent[key] = true
		if nd.commits[key] == nil {
			nd.commits[key] = map[int]string{}
		}
		nd.commits[key][nd.id] = m.Digest
	}
	nd.mu.Unlock()
	if send {
		nd.broadcast("/internal/commit", m)
	}
	state := fmt.Sprintf("prepared-pending:%d/%d", count, quorum)
	if count >= quorum {
		state = fmt.Sprintf("prepared:%d/%d", count, quorum)
	}
	return 200, reply{OK: true, Node: nd.id, View: nd.view, Seq: m.Seq, Digest: m.Digest, State: state}
}

func (nd *Node) commit(m msg) (int, reply) {
	nd.mu.Lock()
	if !nd.verify(m) {
		nd.mu.Unlock()
		return 401, reply{Node: nd.id, State: "rejected", Message: "bad HMAC"}
	}
	key := stateKey(m.View, m.Seq)
	if nd.commits[key] == nil {
		nd.commits[key] = map[int]string{}
	}
	nd.commits[key][m.From] = m.Digest
	count := len(nd.commits[key])
	if count >= quorum {
		nd.executed[key] = m.Digest
		nd.mu.Unlock()
		return 200, reply{OK: true, Node: nd.id, View: nd.view, Seq: m.Seq, Digest: m.Digest, State: fmt.Sprintf("committed-local:%d/%d", count, quorum)}
	}
	nd.mu.Unlock()
	return 200, reply{OK: true, Node: nd.id, View: nd.view, Seq: m.Seq, Digest: m.Digest, State: fmt.Sprintf("commit-pending:%d/%d", count, quorum)}
}

func (nd *Node) request(m msg) (int, reply) {
	if nd.id != 0 {
		return 409, reply{Node: nd.id, State: "rejected", Message: "not primary"}
	}
	if m.Seq < 1 || m.Seq > nd.hi {
		return 400, reply{Node: nd.id, State: "rejected", Message: "seq outside watermark"}
	}
	d := digest(m.Req)
	base := msg{From: 0, View: nd.view, Seq: m.Seq, Digest: d}
	base.Sig = sign(nd.key, base.From, base.View, base.Seq, base.Digest)
	code, r := nd.prePrepare(base)
	if code >= 400 {
		return code, r
	}
	for id := 1; id < nodes; id++ {
		outMsg := base
		outMsg.From = 0
		outMsg.Sig = sign(nd.key, 0, outMsg.View, outMsg.Seq, outMsg.Digest)
		code, raw, err := postJSON(nd.client, nd.url(id, "/internal/preprepare"), outMsg)
		if err != nil || code >= 400 {
			return 503, reply{Node: 0, State: "stopped", Message: fmt.Sprintf("backup %d HTTP %d %s %v", id, code, strings.TrimSpace(string(raw)), err)}
		}
	}
	return 200, reply{OK: true, Node: 0, View: nd.view, Seq: m.Seq, Digest: d, State: "request accepted"}
}

func (nd *Node) viewChange(vc viewChange) (int, reply) {
	if len(vc.Sources) < quorum {
		return 409, reply{Node: nd.id, View: nd.view, State: "stopped", Message: "quorum insufficient; no new view"}
	}
	seen := map[int]bool{}
	for _, id := range vc.Sources {
		if id < 0 || id >= nodes {
			return 400, reply{Node: nd.id, State: "rejected", Message: "bad source id"}
		}
		seen[id] = true
	}
	entries := map[int]string{}
	for _, e := range vc.Evidence {
		if !seen[e.Node] {
			return 409, reply{Node: nd.id, State: "rejected", Message: "evidence outside view-change quorum"}
		}
		entries[e.Seq] = e.Digest
	}
	nv := newView{NewView: vc.NewView, Entries: entries}
	for id := 0; id < nodes; id++ {
		if id == nd.id {
			continue
		}
		code, raw, err := postJSON(nd.client, nd.url(id, "/internal/new-view"), nv)
		if err != nil || code >= 400 {
			log.Printf("new-view to node %d: HTTP %d %s %v", id, code, strings.TrimSpace(string(raw)), err)
		}
	}
	nd.mu.Lock()
	nd.view = vc.NewView
	for seq, d := range entries {
		nd.executed[stateKey(nd.view, seq)] = d
	}
	nd.mu.Unlock()
	return 200, reply{OK: true, Node: nd.id, View: nd.view, State: "new-view installed", Message: fmt.Sprintf("replayed %d entries", len(entries))}
}

func (nd *Node) newView(nv newView) (int, reply) {
	nd.mu.Lock()
	nd.view = nv.NewView
	for seq, d := range nv.Entries {
		nd.executed[stateKey(nd.view, seq)] = d
	}
	nd.mu.Unlock()
	return 200, reply{OK: true, Node: nd.id, View: nd.view, State: "new-view installed", Message: fmt.Sprintf("replayed %d entries", len(nv.Entries))}
}

func (nd *Node) state() reply {
	nd.mu.Lock()
	defer nd.mu.Unlock()
	keys := make([]string, 0, len(nd.executed))
	for key := range nd.executed {
		keys = append(keys, key+"="+nd.executed[key])
	}
	sort.Strings(keys)
	conf := make([]string, 0, len(nd.conflict))
	for key := range nd.conflict {
		conf = append(conf, key)
	}
	sort.Strings(conf)
	return reply{OK: true, Node: nd.id, View: nd.view, State: "executed:" + strings.Join(keys, ",") + ";conflict:" + strings.Join(conf, ",")}
}

func runNode() {
	id := envInt("NODE_ID", 0)
	portBase := envInt("PORT_BASE", 58310)
	nd := newNode(id, portBase, []byte(os.Getenv("HMAC_KEY")))
	mux := http.NewServeMux()
	decode := func(r *http.Request, v any, w http.ResponseWriter) bool {
		if err := json.NewDecoder(r.Body).Decode(v); err != nil {
			writeJSON(w, 400, reply{Node: nd.id, State: "rejected", Message: err.Error()})
			return false
		}
		return true
	}
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		nd.mu.Lock()
		defer nd.mu.Unlock()
		writeJSON(w, 200, reply{OK: true, Node: nd.id, View: nd.view, State: "up"})
	})
	mux.HandleFunc("/state", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, nd.state()) })
	mux.HandleFunc("/request", func(w http.ResponseWriter, r *http.Request) {
		var m msg
		if decode(r, &m, w) {
			code, out := nd.request(m)
			writeJSON(w, code, out)
		}
	})
	mux.HandleFunc("/internal/preprepare", func(w http.ResponseWriter, r *http.Request) {
		var m msg
		if decode(r, &m, w) {
			code, out := nd.prePrepare(m)
			writeJSON(w, code, out)
		}
	})
	mux.HandleFunc("/internal/prepare", func(w http.ResponseWriter, r *http.Request) {
		var m msg
		if decode(r, &m, w) {
			code, out := nd.prepare(m)
			writeJSON(w, code, out)
		}
	})
	mux.HandleFunc("/internal/commit", func(w http.ResponseWriter, r *http.Request) {
		var m msg
		if decode(r, &m, w) {
			code, out := nd.commit(m)
			writeJSON(w, code, out)
		}
	})
	mux.HandleFunc("/view-change", func(w http.ResponseWriter, r *http.Request) {
		var vc viewChange
		if decode(r, &vc, w) {
			code, out := nd.viewChange(vc)
			writeJSON(w, code, out)
		}
	})
	mux.HandleFunc("/internal/new-view", func(w http.ResponseWriter, r *http.Request) {
		var nv newView
		if decode(r, &nv, w) {
			code, out := nd.newView(nv)
			writeJSON(w, code, out)
		}
	})
	addr := fmt.Sprintf("127.0.0.1:%d", portBase+id)
	log.Printf("node %d listening on %s view=%d", id, addr, nd.view)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func runClient() {
	portBase := envInt("PORT_BASE", 58310)
	key := []byte(os.Getenv("HMAC_KEY"))
	c := &http.Client{Timeout: 3 * time.Second}
	signed := func(from, view, seq int, d string) msg {
		return msg{From: from, View: view, Seq: seq, Digest: d, Sig: sign(key, from, view, seq, d)}
	}

	fmt.Println("=== 健康状态：四个真 HTTP 进程 ===")
	for id := 0; id < nodes; id++ {
		code, raw, err := getJSON(c, fmt.Sprintf("http://127.0.0.1:%d/health", portBase+id))
		printHTTP(fmt.Sprintf("node %d /health", id), code, raw, err)
	}

	fmt.Println("\n=== 正常路径：三阶段提交 pay-7 ===")
	code, raw, err := postJSON(c, fmt.Sprintf("http://127.0.0.1:%d/request", portBase), msg{From: 99, View: 1, Seq: 7, Req: "pay-7"})
	printHTTP("client -> primary /request seq=7", code, raw, err)
	for id := 0; id < nodes; id++ {
		code, raw, err = getJSON(c, fmt.Sprintf("http://127.0.0.1:%d/state", portBase+id))
		printHTTP(fmt.Sprintf("node %d /state", id), code, raw, err)
	}

	fmt.Println("\n=== 失败路径一：主对两个备说不同的话（equivocation）===")
	dA := digest("loan-A")
	dB := digest("loan-B")
	code, raw, err = postJSON(c, fmt.Sprintf("http://127.0.0.1:%d/internal/preprepare", portBase+1), signed(0, 1, 8, dA))
	printHTTP("primary -> node 1 pre-prepare seq=8 dA", code, raw, err)
	code, raw, err = postJSON(c, fmt.Sprintf("http://127.0.0.1:%d/internal/preprepare", portBase+2), signed(0, 1, 8, dB))
	printHTTP("primary -> node 2 pre-prepare seq=8 dB", code, raw, err)
	code, raw, err = postJSON(c, fmt.Sprintf("http://127.0.0.1:%d/internal/prepare", portBase+3), signed(1, 1, 8, dA))
	printHTTP("node 1 -> node 3 prepare dA", code, raw, err)
	code, raw, err = postJSON(c, fmt.Sprintf("http://127.0.0.1:%d/internal/prepare", portBase+3), signed(2, 1, 8, dB))
	printHTTP("node 2 -> node 3 prepare dB", code, raw, err)
	code, raw, err = getJSON(c, fmt.Sprintf("http://127.0.0.1:%d/state", portBase+3))
	printHTTP("node 3 /state", code, raw, err)

	fmt.Println("\n=== 失败路径二：水位线拒绝超大序号 ===")
	code, raw, err = postJSON(c, fmt.Sprintf("http://127.0.0.1:%d/request", portBase), msg{From: 99, View: 1, Seq: 500, Req: "pay-500"})
	printHTTP("client -> primary /request seq=500", code, raw, err)

	fmt.Println("\n=== 失败路径三：view-change  quorum 不足就停服 ===")
	vc := viewChange{NewView: 2, Sources: []int{1, 2}}
	vc.Evidence = append(vc.Evidence, struct {
		Node   int    `json:"node"`
		Seq    int    `json:"seq"`
		Digest string `json:"digest"`
	}{Node: 2, Seq: 7, Digest: digest("pay-7")})
	code, raw, err = postJSON(c, fmt.Sprintf("http://127.0.0.1:%d/view-change", portBase+1), vc)
	printHTTP("node 1 /view-change sources=[1,2]", code, raw, err)

	fmt.Println("\n=== 视图切换：2f+1 份证据带过已提交请求 ===")
	vc.Sources = []int{1, 2, 3}
	code, raw, err = postJSON(c, fmt.Sprintf("http://127.0.0.1:%d/view-change", portBase+1), vc)
	printHTTP("node 1 /view-change sources=[1,2,3]", code, raw, err)
	for id := 0; id < nodes; id++ {
		code, raw, err = getJSON(c, fmt.Sprintf("http://127.0.0.1:%d/state", portBase+id))
		printHTTP(fmt.Sprintf("node %d /state", id), code, raw, err)
	}
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "check":
			fmt.Printf("node=%d port_base=%d n=%d f=%d quorum=%d view=%d watermark=[1,%d] hmac=%s\n",
				envInt("NODE_ID", 0), envInt("PORT_BASE", 58310), nodes, f, quorum, envInt("VIEW", 1), envInt("WATERMARK_HI", 200), os.Getenv("HMAC_KEY"))
			return
		case "client":
			runClient()
			return
		case "node":
			runNode()
			return
		}
	}
	runNode()
}

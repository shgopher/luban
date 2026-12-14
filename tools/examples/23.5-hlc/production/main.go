package main

import (
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

const (
	defaultDSN = "root:luban249Qa@tcp(127.0.0.1:13349)/lab235?parseTime=true"
	addrA      = "127.0.0.1:38081"
	addrB      = "127.0.0.1:38082"
)

type node struct {
	mu  sync.Mutex
	pt  int64
	l   uint32
	now int64
}

func max3(a, b, c int64) int64 {
	if b > a {
		a = b
	}
	if c > a {
		a = c
	}
	return a
}

// tick 与 recv 的规则和原理版一致；生产版只是把它们放在两个 HTTP 节点里。
func (n *node) tick() (string, int64, uint32) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.now > n.pt {
		n.pt, n.l = n.now, 0
		return "now 胜出（逻辑清零）", n.pt, n.l
	}
	n.l++
	return "now 未前进（逻辑+1）", n.pt, n.l
}

func (n *node) recv(mPt int64, mL uint32) (string, int64, uint32) {
	n.mu.Lock()
	defer n.mu.Unlock()
	mx := max3(n.now, n.pt, mPt)
	branch := ""
	switch {
	case mx == n.pt && mx == mPt:
		if n.l > mL {
			n.l++
		} else {
			n.l = mL + 1
		}
		branch = "本地与消息同 pt（较大 l +1）"
	case mx == n.pt:
		n.l++
		branch = "本地 pt 胜出（逻辑+1）"
	case mx == mPt:
		n.l = mL + 1
		branch = "消息 pt 胜出（消息 l +1）"
	default:
		n.l = 0
		branch = "now 胜出（逻辑清零）"
	}
	n.pt = mx
	return branch, n.pt, n.l
}

func (n *node) stamp() (int64, uint32) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.pt, n.l
}

func (n *node) setClock(now int64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.now = now
}

var nodes = map[string]*node{}

func writeStamp(w http.ResponseWriter, branch string, pt int64, l uint32) {
	fmt.Fprintf(w, "%s|%d|%d\n", branch, pt, l)
}

func handler(n *node) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/health":
			fmt.Fprint(w, "ok\n")
		case "/stamp":
			pt, l := n.stamp()
			fmt.Fprintf(w, "%d|%d\n", pt, l)
		case "/clock":
			now, err := strconv.ParseInt(q.Get("now"), 10, 64)
			if err != nil {
				http.Error(w, "bad now: "+err.Error(), http.StatusBadRequest)
				return
			}
			n.setClock(now)
			fmt.Fprintf(w, "now=%d\n", now)
		case "/recv":
			pt, err := strconv.ParseInt(q.Get("pt"), 10, 64)
			if err != nil {
				http.Error(w, "bad pt: "+err.Error(), http.StatusBadRequest)
				return
			}
			l64, err := strconv.ParseUint(q.Get("l"), 10, 32)
			if err != nil {
				http.Error(w, "bad l: "+err.Error(), http.StatusBadRequest)
				return
			}
			b, p, l := n.recv(pt, uint32(l64))
			writeStamp(w, b, p, l)
		case "/event":
			b, p, l := n.tick()
			writeStamp(w, b, p, l)
		default:
			http.NotFound(w, r)
		}
	}
}

func waitHealth(addr string) error {
	for i := 0; i < 30; i++ {
		resp, err := http.Get("http://" + addr + "/health")
		if err == nil {
			resp.Body.Close()
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("%s 未就绪", addr)
}

func call(addr, path string) (string, error) {
	resp, err := http.Get("http://" + addr + path)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return strings.TrimSpace(string(body)), nil
}

func parseStamp(s string) (string, int64, uint32, error) {
	parts := strings.Split(s, "|")
	if len(parts) != 3 {
		return "", 0, 0, fmt.Errorf("bad stamp response: %s", s)
	}
	pt, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return "", 0, 0, err
	}
	l64, err := strconv.ParseUint(parts[2], 10, 32)
	return parts[0], pt, uint32(l64), err
}

func dbOpen(dsn string) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	if err = db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func setup(dsn string) error {
	rootDSN := dsn[:strings.LastIndex(dsn, "/")+1]
	db, err := dbOpen(rootDSN)
	if err != nil {
		return err
	}
	defer db.Close()
	var version string
	if err = db.QueryRow("SELECT VERSION()").Scan(&version); err != nil {
		return err
	}
	if _, err = db.Exec("CREATE DATABASE IF NOT EXISTS lab235 CHARACTER SET utf8mb4"); err != nil {
		return err
	}
	db2, err := dbOpen(dsn)
	if err != nil {
		return err
	}
	defer db2.Close()
	_, err = db2.Exec(`CREATE TABLE IF NOT EXISTS hlc_events_235 (
		run_id VARCHAR(32) NOT NULL,
		id VARCHAR(32) NOT NULL,
		pt BIGINT NOT NULL,
		l INT NOT NULL,
		payload VARCHAR(64) NOT NULL,
		PRIMARY KEY (run_id, id),
		KEY idx_hlc (run_id, pt, l)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	if err != nil {
		return err
	}
	fmt.Printf("MySQL %s：库 lab235 / 表 hlc_events_235 已存在；只创建，未删除任何既有对象。\n", version)
	return nil
}

func main() {
	mode := "demo"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	dsn := os.Getenv("HLC235_DSN")
	if dsn == "" {
		dsn = defaultDSN
	}
	if mode == "setup" {
		if err := setup(dsn); err != nil {
			fmt.Fprintln(os.Stderr, "setup 失败:", err)
			os.Exit(2)
		}
		return
	}
	if mode != "demo" {
		fmt.Fprintln(os.Stderr, "用法: hlc235 [setup|demo]")
		os.Exit(2)
	}
	db, err := dbOpen(dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, "连库失败:", err)
		os.Exit(2)
	}
	defer db.Close()
	dry := os.Getenv("HLC235_DRYRUN") == "1"
	runID := os.Getenv("HLC235_RUN")
	if runID == "" {
		runID = "r1"
	}
	nodes["a"] = &node{now: 100}
	nodes["b"] = &node{now: 99}
	sa := &http.Server{Addr: addrA, Handler: handler(nodes["a"])}
	sb := &http.Server{Addr: addrB, Handler: handler(nodes["b"])}
	go sa.ListenAndServe()
	go sb.ListenAndServe()
	defer sa.Close()
	defer sb.Close()
	if err = waitHealth(addrA); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(3)
	}
	if err = waitHealth(addrB); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(3)
	}
	fmt.Printf("节点就绪：A=%s（假时钟 now=100） B=%s（假时钟 now=99） run_id=%s dryrun=%t\n", addrA, addrB, runID, dry)
	step := 0
	event := func(node, id, addr string) (int64, uint32) {
		step++
		s, err := call(addr, "/event?node="+node)
		if err != nil {
			fmt.Fprintln(os.Stderr, "event 失败:", err)
			os.Exit(3)
		}
		branch, pt, l, err := parseStamp(s)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(3)
		}
		if dry {
			fmt.Printf("%d  %s  事件 %s  %-26s  (%d,%d)  [DRY-RUN 不写库]\n", step, node, id, branch, pt, l)
		} else {
			_, err = db.Exec(`INSERT INTO hlc_events_235 (run_id,id,pt,l,payload) VALUES (?,?,?,?,?)
				ON DUPLICATE KEY UPDATE pt=VALUES(pt), l=VALUES(l), payload=VALUES(payload)`, runID, id, pt, l, node+":"+id)
			if err != nil {
				fmt.Fprintln(os.Stderr, "写库失败:", err)
				os.Exit(2)
			}
			fmt.Printf("%d  %s  事件 %s  %-26s  (%d,%d)  已落库\n", step, node, id, branch, pt, l)
		}
		return pt, l
	}
	recv := func(node, addr string, pt int64, l uint32) {
		step++
		s, err := call(addr, fmt.Sprintf("/recv?node=%s&pt=%d&l=%d", node, pt, l))
		if err != nil {
			fmt.Fprintln(os.Stderr, "recv 失败:", err)
			os.Exit(3)
		}
		branch, p, ll, err := parseStamp(s)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(3)
		}
		fmt.Printf("%d  %s  收消息 (%d,%d)  %-26s  (%d,%d)\n", step, node, pt, l, branch, p, ll)
	}
	setClock := func(node, addr string, now int64) {
		step++
		s, err := call(addr, fmt.Sprintf("/clock?node=%s&now=%d", node, now))
		if err != nil || s != fmt.Sprintf("now=%d", now) {
			fmt.Fprintln(os.Stderr, "调钟失败:", s, err)
			os.Exit(3)
		}
		fmt.Printf("%d  %s  故障注入：假时钟设为 %d（模拟 NTP 跳变）\n", step, node, now)
	}

	_, _ = event("A", "e1", addrA)
	aPt, aL := event("A", "e2", addrA)
	recv("B", addrB, aPt, aL)      // 消息里的 (100,1) 由 HTTP 从 A 传到 B
	_, _ = event("B", "e3", addrB) // now=99，物理分量仍停在 100
	setClock("B", addrB, 103)
	_, _ = event("B", "e4", addrB)
	setClock("B", addrB, 101) // 回拨 2ms
	bPt, bL := event("B", "e5", addrB)
	recv("A", addrA, bPt, bL) // B 的 (103,1) 经 HTTP 回到 A
	_, _ = event("A", "e6", addrA)

	var cnt int
	if err = db.QueryRow("SELECT COUNT(*) FROM hlc_events_235 WHERE run_id=?", runID).Scan(&cnt); err != nil {
		fmt.Fprintln(os.Stderr, "计数失败:", err)
		os.Exit(2)
	}
	fmt.Printf("落库计数：run_id=%s 共 %d 行（dryrun=%t，重复运行同 run_id 覆盖不新增）\n", runID, cnt, dry)

	rows, err := db.Query(`SELECT id,pt,l FROM hlc_events_235 WHERE run_id=? AND pt>100 AND pt<103 ORDER BY pt,l`, runID)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	phys := 0
	for rows.Next() {
		var id string
		var pt int64
		var l uint32
		rows.Scan(&id, &pt, &l)
		phys++
	}
	rows.Close()
	fmt.Printf("只按物理分量查 (100,103) 开区间：%d 行\n", phys)

	rows, err = db.Query(`SELECT id,pt,l FROM hlc_events_235 WHERE run_id=? AND
		((pt>100 AND pt<103) OR (pt=100 AND l>=1) OR (pt=103 AND l<=0)) ORDER BY pt,l`, runID)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Print("按 (pt,l) 一起查同一区间：")
	for rows.Next() {
		var id string
		var pt int64
		var l uint32
		rows.Scan(&id, &pt, &l)
		fmt.Printf(" %s=(%d,%d)", id, pt, l)
	}
	rows.Close()
	fmt.Println()

	bad, err := http.Get("http://" + addrB + "/recv?node=b&pt=nope&l=1")
	if err != nil {
		fmt.Fprintln(os.Stderr, "坏消息请求失败:", err)
		os.Exit(3)
	}
	badBody, _ := io.ReadAll(bad.Body)
	bad.Body.Close()
	fmt.Printf("坏消息回显：HTTP %s %s", bad.Status, strings.TrimSpace(string(badBody)))
	fmt.Println("\n未删除任何库、表或行；需要回滚时先停服务，再按用户确认的清单处理。")
}

package main

// 68.6 生产版：一个最小的风控决策服务。
// 它从 Redis 读取「active 指向哪个版本 + 该版本的 JSON 阈值配置」，
// 校验非法阈值并回退到内存里的 last-good；/batch 用原理版同一组 10 个样本算成本。
// 只依赖 Go 标准库（内置最小 RESP 客户端），方便在 golang:1.27.1-bookworm 里直接跑。

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type config struct {
	Version   string  `json:"version"`
	Threshold float64 `json:"threshold"`
	CFP       float64 `json:"cfp"`
	CFN       float64 `json:"cfn"`
}

func (c config) validate() error {
	if c.Version == "" {
		return fmt.Errorf("version 为空")
	}
	if !(c.Threshold > 0 && c.Threshold < 1) {
		return fmt.Errorf("threshold %.3f 不在 (0,1) 区间", c.Threshold)
	}
	if c.CFP <= 0 || c.CFN <= 0 {
		return fmt.Errorf("cfp=%.0f cfn=%.0f 必须都大于 0", c.CFP, c.CFN)
	}
	return nil
}

// respDo 按 Redis 的 RESP 协议发一条命令：写「*参数个数\r\n$长度\r\n值\r\n…」，读一行或一个批量串。
// 生产代码通常用 go-redis 客户端，这里用标准库是为了示例不引入第三方依赖。
func respDo(addr string, args ...string) (string, error) {
	conn, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(500 * time.Millisecond))
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := io.WriteString(conn, b.String()); err != nil {
		return "", err
	}
	r := bufio.NewReader(conn)
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if strings.HasPrefix(line, "-") {
		return "", fmt.Errorf("redis: %s", line[1:])
	}
	if strings.HasPrefix(line, "$") {
		n, _ := strconv.Atoi(line[1:])
		if n < 0 {
			return "", fmt.Errorf("key not found")
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", err
		}
		return string(buf[:n]), nil
	}
	return strings.TrimPrefix(line, ":"), nil
}

type service struct {
	addr     string
	mu       sync.Mutex
	lastGood *config
}

func (s *service) fallback(reason string) (*config, string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	log.Printf("WARN %s", reason)
	if s.lastGood == nil {
		return nil, "", reason + "；内存里没有 last-good"
	}
	return s.lastGood, "last-good", reason + "；沿用 last-good " + s.lastGood.Version
}

func (s *service) load() (*config, string, string) {
	version, err := respDo(s.addr, "GET", "risk:threshold:active")
	if err != nil {
		return s.fallback("读取 active 失败：" + err.Error())
	}
	raw, err := respDo(s.addr, "GET", "risk:threshold:"+version)
	if err != nil {
		return s.fallback("读取配置 " + version + " 失败：" + err.Error())
	}
	var c config
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return s.fallback("配置 " + version + " 不是合法 JSON：" + err.Error())
	}
	if err := c.validate(); err != nil {
		return s.fallback("配置 " + version + " 被拒：" + err.Error())
	}
	s.mu.Lock()
	s.lastGood = &c
	s.mu.Unlock()
	return &c, "redis", ""
}

// samples 与原理版是同一组 10 个请求（8 好 + 2 坏）。
var samples = []struct {
	score float64
	bad   bool
}{
	{0.15, false}, {0.25, false}, {0.35, false}, {0.45, false},
	{0.55, false}, {0.65, false}, {0.75, false}, {0.85, false},
	{0.50, true}, {0.80, true},
}

func (s *service) batch(w http.ResponseWriter, r *http.Request) {
	cfg, source, note := s.load()
	if cfg == nil {
		http.Error(w, "503 没有可用配置："+note, http.StatusServiceUnavailable)
		return
	}
	fp, fn := 0, 0
	for _, sm := range samples {
		flagged := sm.score >= cfg.Threshold
		if flagged && !sm.bad {
			fp++
		}
		if !flagged && sm.bad {
			fn++
		}
	}
	cost := float64(fp)*cfg.CFP + float64(fn)*cfg.CFN
	fmt.Fprintf(w, "config=%s source=%s threshold=%.3f FP=%d FN=%d cost=%.0f",
		cfg.Version, source, cfg.Threshold, fp, fn, cost)
	if note != "" {
		fmt.Fprintf(w, " | %s", note)
	}
	fmt.Fprintln(w)
}

func (s *service) decide(w http.ResponseWriter, r *http.Request) {
	score, err := strconv.ParseFloat(r.URL.Query().Get("score"), 64)
	if err != nil || score < 0 || score > 1 {
		http.Error(w, "score 必须是 0~1 的小数", http.StatusBadRequest)
		return
	}
	cfg, source, note := s.load()
	if cfg == nil {
		http.Error(w, "503 没有可用配置："+note, http.StatusServiceUnavailable)
		return
	}
	decision := "pass"
	if score >= cfg.Threshold {
		decision = "reject"
	}
	fmt.Fprintf(w, "config=%s source=%s threshold=%.3f score=%.3f decision=%s",
		cfg.Version, source, cfg.Threshold, score, decision)
	if note != "" {
		fmt.Fprintf(w, " | %s", note)
	}
	fmt.Fprintln(w)
}

func main() {
	addr := flag.String("redis", "127.0.0.1:6379", "Redis 地址 host:port")
	listen := flag.String("listen", ":8080", "HTTP 监听地址")
	flag.Parse()
	s := &service{addr: *addr}
	http.HandleFunc("/batch", s.batch)
	http.HandleFunc("/decide", s.decide)
	log.Printf("riskd listening on %s, redis=%s", *listen, *addr)
	log.Fatal(http.ListenAndServe(*listen, nil))
}
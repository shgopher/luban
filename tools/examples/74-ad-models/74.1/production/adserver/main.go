package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type Candidate struct {
	ID      string  `json:"id"`
	BidType string  `json:"bid_type"` // CPM / CPC / CPA
	Bid     float64 `json:"bid"`      // CPM 元/千次曝光，CPC 元/次点击，CPA 元/次转化
	PCTR    float64 `json:"pctr"`     // 预估点击率：每次曝光被点击的概率
	PCVR    float64 `json:"pcvr"`     // 预估转化率：每次点击后转化的概率
}

type BidRecord struct {
	Campaign string  `json:"campaign"`
	BidType  string  `json:"bid_type"`
	Price    float64 `json:"price"`
	ECPM     float64 `json:"ecpm"`
}

// redisClient 只实现本节用到的几条 Redis 命令，按 RESP 协议收发；
// 真实项目直接用 go-redis 等客户端即可。
type redisClient struct{ addr string }

var errNil = errors.New("nil bulk reply")

func (c *redisClient) do(args ...string) (string, error) {
	conn, err := net.DialTimeout("tcp", c.addr, 300*time.Millisecond)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := conn.Write([]byte(b.String())); err != nil {
		return "", err
	}
	return readReply(bufio.NewReader(conn))
}

func readReply(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return "", errors.New("empty reply")
	}
	switch line[0] {
	case '+':
		return line[1:], nil
	case '-':
		return "", errors.New(line[1:])
	case ':':
		return line[1:], nil
	case '$':
		n, _ := strconv.Atoi(line[1:])
		if n < 0 {
			return "", errNil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", err
		}
		return string(buf[:n]), nil
	default:
		return "", fmt.Errorf("unsupported reply: %s", line)
	}
}

var (
	rc         redisClient
	candidates []Candidate
	slowMs     int
)

func ecpm(c Candidate) float64 {
	switch c.BidType {
	case "CPM":
		return c.Bid
	case "CPC":
		return c.Bid * c.PCTR * 1000
	case "CPA":
		return c.Bid * c.PCTR * c.PCVR * 1000
	}
	return 0
}

func eventCost(rec BidRecord) float64 {
	if rec.BidType == "CPM" {
		return rec.Price / 1000
	}
	return rec.Price
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func redisDown(w http.ResponseWriter) {
	writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "redis_unavailable"})
}

func bidHandler(w http.ResponseWriter, r *http.Request) {
	if slowMs > 0 {
		time.Sleep(time.Duration(slowMs) * time.Millisecond)
	}

	best := Candidate{}
	bestECPM, bestBudget := 0.0, 0.0
	for _, c := range candidates {
		raw, err := rc.do("GET", "budget:"+c.ID)
		b := 0.0
		if err == nil {
			b, _ = strconv.ParseFloat(raw, 64)
		} else if err != errNil {
			redisDown(w)
			return
		}
		if b <= 0 {
			continue
		}
		if e := ecpm(c); e > bestECPM {
			best, bestECPM, bestBudget = c, e, b
		}
	}
	if bestECPM == 0 {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"no_bid": "true", "reason": "no_eligible_candidate",
		})
		return
	}

	id := fmt.Sprintf("bid-%d", time.Now().UnixNano())
	rec := BidRecord{Campaign: best.ID, BidType: best.BidType, Price: best.Bid, ECPM: bestECPM}
	raw, _ := json.Marshal(rec)
	if _, err := rc.do("SET", "bid:"+id, string(raw), "EX", "600"); err != nil {
		redisDown(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"bid_id": id, "campaign": best.ID, "bid_type": best.BidType,
		"ecpm": bestECPM, "budget_left": bestBudget, "currency": "CNY",
	})
}

// Lua 在 Redis 内部原子执行：先比较预算，够扣才扣，避免并发超花。
const budgetLua = `local b = tonumber(redis.call("GET", KEYS[1]) or "0")
local c = tonumber(ARGV[1])
if b < c then return -1 end
redis.call("INCRBYFLOAT", KEYS[1], -c)
return 1`

func eventHandler(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	bidID, eventID, eventType := q.Get("bid_id"), q.Get("event_id"), q.Get("type")
	if bidID == "" || eventID == "" || eventType == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing bid_id/event_id/type"})
		return
	}

	bidRaw, err := rc.do("GET", "bid:"+bidID)
	if err == errNil {
		writeJSON(w, http.StatusOK, map[string]any{"billed": false, "reason": "unknown_bid", "bid_id": bidID})
		return
	}
	if err != nil {
		redisDown(w)
		return
	}
	var rec BidRecord
	if err := json.Unmarshal([]byte(bidRaw), &rec); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"billed": false, "reason": "bad_bid_record"})
		return
	}

	wantType := map[string]string{"CPM": "impression", "CPC": "click", "CPA": "conversion"}[rec.BidType]
	if eventType != wantType {
		writeJSON(w, http.StatusOK, map[string]any{
			"billed": false, "reason": "not_billable",
			"campaign": rec.Campaign, "bid_type": rec.BidType,
		})
		return
	}

	// 幂等：同一个 event_id 只允许计费一次（只对真正可计费的事件登记）
	if _, err := rc.do("SET", "event:"+eventID, "1", "NX", "EX", "86400"); err == errNil {
		writeJSON(w, http.StatusOK, map[string]any{
			"billed": false, "reason": "duplicate_event", "event_id": eventID,
		})
		return
	} else if err != nil {
		redisDown(w)
		return
	}

	cost := eventCost(rec)
	res, err := rc.do("EVAL", budgetLua, "1", "budget:"+rec.Campaign,
		strconv.FormatFloat(cost, 'f', -1, 64))
	if err != nil {
		redisDown(w)
		return
	}
	if res == "-1" {
		writeJSON(w, http.StatusOK, map[string]any{
			"billed": false, "reason": "budget_exhausted", "campaign": rec.Campaign,
		})
		return
	}
	left, _ := rc.do("GET", "budget:"+rec.Campaign)
	leftVal, _ := strconv.ParseFloat(left, 64)
	writeJSON(w, http.StatusOK, map[string]any{
		"billed": true, "campaign": rec.Campaign, "bid_type": rec.BidType,
		"cost": cost, "budget_left": leftVal,
	})
}

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8081"
	}
	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "redis:6379"
	}
	cfgPath := os.Getenv("CANDIDATES")
	if cfgPath == "" {
		cfgPath = "/app/candidates.json"
	}
	slowMs, _ = strconv.Atoi(os.Getenv("SLOW_MS"))
	rc = redisClient{addr: redisAddr}

	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		log.Fatalf("read candidates: %v", err)
	}
	if err := json.Unmarshal(raw, &candidates); err != nil {
		log.Fatalf("parse candidates: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/bid", bidHandler)
	mux.HandleFunc("/event", eventHandler)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "slow_ms": strconv.Itoa(slowMs)})
	})
	log.Printf("adserver listening on %s (redis=%s, candidates=%s, slow_ms=%d)", addr, redisAddr, cfgPath, slowMs)
	log.Fatal(http.ListenAndServe(addr, mux))
}
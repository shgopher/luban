package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------- 最小 Redis 客户端：只实现 LRANGE / DEL / RPUSH，够本演示用 ----------

type redisClient struct {
	addr    string
	timeout time.Duration
}

type respError string

func (e respError) Error() string { return string(e) }

func (c *redisClient) do(args ...string) (any, error) {
	conn, err := net.DialTimeout("tcp", c.addr, c.timeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(c.timeout))
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := conn.Write([]byte(b.String())); err != nil {
		return nil, err
	}
	return readResp(bufio.NewReader(conn))
}

func readResp(r *bufio.Reader) (any, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return nil, errors.New("empty redis reply")
	}
	switch line[0] {
	case '+':
		return line[1:], nil
	case '-':
		return nil, respError(line[1:])
	case ':':
		return strconv.ParseInt(line[1:], 10, 64)
	case '$':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return nil, err
		}
		if n < 0 {
			return nil, nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		return string(buf[:n]), nil
	case '*':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return nil, err
		}
		if n < 0 {
			return nil, nil
		}
		arr := make([]any, 0, n)
		for i := 0; i < n; i++ {
			v, err := readResp(r)
			if err != nil {
				return nil, err
			}
			arr = append(arr, v)
		}
		return arr, nil
	default:
		return nil, fmt.Errorf("unexpected redis reply: %q", line)
	}
}

func (c *redisClient) lrange(key string, start, stop int) ([]string, error) {
	v, err := c.do("LRANGE", key, strconv.Itoa(start), strconv.Itoa(stop))
	if err != nil {
		return nil, err
	}
	arr, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("LRANGE %s: unexpected reply %T", key, v)
	}
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		s, ok := x.(string)
		if !ok {
			return nil, fmt.Errorf("LRANGE %s: element is %T", key, x)
		}
		out = append(out, s)
	}
	return out, nil
}

// ---------- 演示数据：5 个物品、2 个用户，两个版本 ----------

type item struct {
	id            string
	vecV1, vecV2  []float64
	ctr, isNew    float64
	batchDiscount float64
	rtDiscount    float64
}

var catalog = map[string]item{
	"i1": {"i1", []float64{1, 0, 0, 0}, []float64{0.1, 0, 0.9, 0}, 0.10, 0, 0.10, 0.20},
	"i2": {"i2", []float64{0.9, 0.1, 0, 0}, []float64{0.7, 0.7, 0, 0}, 0.08, 0, 0.10, 0.05},
	"i3": {"i3", []float64{0.7, 0.7, 0, 0}, []float64{0.05, 0, 0, 0.95}, 0.12, 0, 0.10, 0.30},
	"i4": {"i4", []float64{0.1, 0, 0.9, 0}, []float64{1, 0, 0, 0}, 0.05, 1, 0.10, 0.10},
	"i5": {"i5", []float64{0.05, 0, 0, 0.95}, []float64{0.9, 0.1, 0, 0}, 0.04, 1, 0.10, 0.15},
}

var seedLists = map[string]map[string][]string{
	"v1": {
		"rec:v1:u1":      {"i2", "i1"},
		"rec:v1:u2":      {"i1", "i3"},
		"rec:v1:popular": {"i1", "i2", "i3"},
	},
	"v2": {
		"rec:v2:u1":      {"i4", "i5"},
		"rec:v2:u2":      {"i5", "i4"},
		"rec:v2:popular": {"i5", "i4"},
	},
}

type modelWeights struct {
	w    [3]float64 // 依次乘 batch_ctr、is_new、实时折扣
	bias float64
}

var models = map[string]modelWeights{
	"v1": {[3]float64{2.0, 0.5, 1.0}, 0.0},
	"v2": {[3]float64{1.0, 0.5, 2.0}, 0.0},
}

func (it item) vec(version string) []float64 {
	if version == "v2" {
		return it.vecV2
	}
	return it.vecV1
}

// ---------- Qdrant HTTP：建集合、灌点、相似检索 ----------

type qdrant struct {
	base   string
	client *http.Client
}

func (q *qdrant) seed(collection, vecVersion string) error {
	req, _ := http.NewRequest(http.MethodDelete, q.base+"/collections/"+collection, nil)
	if resp, err := q.client.Do(req); err == nil {
		resp.Body.Close() // 404 也正常，随后会重建
	}
	body := `{"vectors":{"size":4,"distance":"Dot"}}`
	req, _ = http.NewRequest(http.MethodPut, q.base+"/collections/"+collection, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := q.client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("create collection: HTTP %d", resp.StatusCode)
	}
	type point struct {
		ID      int            `json:"id"`
		Vector  []float64      `json:"vector"`
		Payload map[string]any `json:"payload"`
	}
	ids := []string{"i1", "i2", "i3", "i4", "i5"}
	pts := make([]point, 0, len(ids))
	for i, id := range ids {
		pts = append(pts, point{i + 1, catalog[id].vec(vecVersion), map[string]any{"item": id}})
	}
	payload, _ := json.Marshal(map[string]any{"points": pts})
	req, _ = http.NewRequest(http.MethodPut, q.base+"/collections/"+collection+"/points?wait=true", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	resp, err = q.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("upsert points: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	return nil
}

func (q *qdrant) search(collection string, vector []float64, limit int) ([]string, error) {
	payload, _ := json.Marshal(map[string]any{
		"vector":       vector,
		"limit":        limit,
		"with_payload": true,
	})
	url := q.base + "/collections/" + collection + "/points/search"
	resp, err := q.client.Post(url, "application/json", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("qdrant search: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var parsed struct {
		Result []struct {
			Score   float64        `json:"score"`
			Payload map[string]any `json:"payload"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(parsed.Result))
	for _, p := range parsed.Result {
		if id, ok := p.Payload["item"].(string); ok {
			out = append(out, id)
		}
	}
	return out, nil
}

// ---------- 在线服务：实时特征服务 + 推荐网关 ----------

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func startFeatureServer(addr string) {
	mux := http.NewServeMux()
	mux.HandleFunc("/feature", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("item")
		delay, _ := strconv.Atoi(r.URL.Query().Get("delay"))
		if delay > 0 {
			time.Sleep(time.Duration(delay) * time.Millisecond)
		}
		it, ok := catalog[id]
		if !ok {
			http.Error(w, "unknown item "+id, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"item":%q,"discount":%.2f}`, id, it.rtDiscount)
	})
	log.Printf("feature server listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("feature server: %v", err)
	}
}

type recommendResp struct {
	Version         string             `json:"version"`
	Collection      string             `json:"collection"`
	ModelVersion    string             `json:"model_version"`
	User            string             `json:"user"`
	CandidateSource string             `json:"candidate_source"`
	Candidates      []string           `json:"candidates"`
	VectorTop       []string           `json:"vector_top,omitempty"`
	Ranked          []string           `json:"ranked"`
	Scores          map[string]float64 `json:"scores"`
	Degraded        []string           `json:"degraded,omitempty"`
	Errors          []string           `json:"errors,omitempty"`
}

func main() {
	mode := flag.String("mode", "gateway", "gateway | seed")
	seedVersion := flag.String("seed-version", "v1", "v1 | v2")
	listen := flag.String("listen", ":8080", "gateway listen address")
	flag.Parse()

	redisAddr := env("REDIS_ADDR", "luban638-redis:6379")
	qdrantAddr := env("QDRANT_ADDR", "http://luban638-qdrant:6333")
	rc := &redisClient{addr: redisAddr, timeout: 5 * time.Second}
	q := &qdrant{base: qdrantAddr, client: &http.Client{Timeout: 15 * time.Second}}

	if *mode == "seed" {
		v := *seedVersion
		lists := seedLists[v]
		keys := make([]string, 0, len(lists))
		for k := range lists {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if _, err := rc.do("DEL", k); err != nil {
				log.Fatalf("redis DEL %s: %v", k, err)
			}
			args := append([]string{"RPUSH", k}, lists[k]...)
			if _, err := rc.do(args...); err != nil {
				log.Fatalf("redis RPUSH %s: %v", k, err)
			}
			fmt.Printf("seed redis %s -> %v\n", k, lists[k])
		}
		collection := "items_" + v
		if err := q.seed(collection, v); err != nil {
			log.Fatalf("seed qdrant %s: %v", collection, err)
		}
		fmt.Printf("seed qdrant collection %s -> 5 points (dim=4, distance=Dot)\n", collection)
		return
	}

	version := env("REC_VERSION", "v1")
	collection := env("QDRANT_COLLECTION", "items_v1")
	modelVersion := env("MODEL_VERSION", "v1")
	featureURL := env("FEATURE_URL", "http://127.0.0.1:26384/feature")
	weights, ok := models[modelVersion]
	if !ok {
		log.Fatalf("unknown MODEL_VERSION %q", modelVersion)
	}
	defer log.Printf("gateway stopped (version=%s collection=%s model=%s)", version, collection, modelVersion)

	go startFeatureServer("127.0.0.1:26384")
	time.Sleep(100 * time.Millisecond)

	featureClient := &http.Client{Timeout: 100 * time.Millisecond}
	mux := http.NewServeMux()
	mux.HandleFunc("/recommend", func(w http.ResponseWriter, r *http.Request) {
		user := r.URL.Query().Get("u")
		if user == "" {
			user = "u1"
		}
		qv := []float64{1, 0, 0, 0}
		if raw := r.URL.Query().Get("qv"); raw != "" {
			parts := strings.Split(raw, ",")
			qv = qv[:0]
			for _, p := range parts {
				f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
				if err != nil {
					http.Error(w, "bad qv", http.StatusBadRequest)
					return
				}
				qv = append(qv, f)
			}
		}
		delay := r.URL.Query().Get("delay")

		resp := recommendResp{
			Version: version, Collection: collection, ModelVersion: modelVersion, User: user,
			Scores: map[string]float64{},
		}
		// 步 1：从 Redis 取预存 Top-K，没有就退到热门榜，再不行退到进程内兜底。
		pre, err := rc.lrange("rec:"+version+":"+user, 0, 9)
		if err != nil {
			resp.CandidateSource = "local_popular"
			resp.Degraded = append(resp.Degraded, "redis_unavailable")
			resp.Errors = append(resp.Errors, "redis: "+err.Error())
			pre = []string{"i1", "i2"}
			log.Printf("user=%s redis error: %v", user, err)
		} else if len(pre) == 0 {
			pop, err := rc.lrange("rec:"+version+":popular", 0, 9)
			if err != nil {
				resp.CandidateSource = "local_popular"
				resp.Degraded = append(resp.Degraded, "redis_unavailable")
				resp.Errors = append(resp.Errors, "redis: "+err.Error())
				pop = []string{"i1", "i2"}
			} else if len(pop) == 0 {
				resp.CandidateSource = "local_popular"
				resp.Degraded = append(resp.Degraded, "popular_miss")
				pop = []string{"i1", "i2"}
			} else {
				resp.CandidateSource = "fallback_popular"
				resp.Degraded = append(resp.Degraded, "precomputed_miss")
			}
			pre = pop
		} else {
			resp.CandidateSource = "precomputed"
		}

		// 步 2：用 Qdrant 做向量召回；出错就保留预存候选，继续走后面的打分。
		vecItems, err := q.search(collection, qv, 3)
		if err != nil {
			resp.Degraded = append(resp.Degraded, "vector_search")
			resp.Errors = append(resp.Errors, err.Error())
			log.Printf("user=%s %v", user, err)
		} else {
			resp.VectorTop = vecItems
		}
		seen := map[string]bool{}
		cands := make([]string, 0, len(pre)+len(vecItems))
		for _, id := range append(append([]string{}, pre...), vecItems...) {
			if !seen[id] {
				seen[id] = true
				cands = append(cands, id)
			}
		}
		resp.Candidates = cands

		// 步 3：线上轻量模型打分；实时特征超过 100ms 就降级用离线批量值。
		for _, id := range cands {
			it := catalog[id]
			discount := it.batchDiscount
			url := fmt.Sprintf("%s?item=%s", featureURL, id)
			if delay != "" {
				url += "&delay=" + delay
			}
			ctx, cancel := context.WithTimeout(r.Context(), 100*time.Millisecond)
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			fresp, ferr := featureClient.Do(req)
			if ferr != nil {
				if !contains(resp.Degraded, "feature_timeout") {
					resp.Degraded = append(resp.Degraded, "feature_timeout")
				}
				resp.Errors = append(resp.Errors, fmt.Sprintf("feature %s: %v", id, ferr))
				log.Printf("user=%s feature %s failed: %v", user, id, ferr)
			} else {
				var parsed struct {
					Discount float64 `json:"discount"`
				}
				_ = json.NewDecoder(fresp.Body).Decode(&parsed)
				fresp.Body.Close()
				discount = parsed.Discount
			}
			cancel()
			score := weights.w[0]*it.ctr + weights.w[1]*it.isNew + weights.w[2]*discount + weights.bias
			resp.Scores[id] = math.Round(score*10000) / 10000
		}
		sort.Slice(cands, func(i, j int) bool {
			if resp.Scores[cands[i]] == resp.Scores[cands[j]] {
				return cands[i] < cands[j]
			}
			return resp.Scores[cands[i]] > resp.Scores[cands[j]]
		})
		resp.Ranked = cands
		w.Header().Set("Content-Type", "application/json")
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		_ = enc.Encode(resp)
	})
	log.Printf("gateway listening on %s (version=%s collection=%s model=%s)", *listen, version, collection, modelVersion)
	if err := http.ListenAndServe(*listen, mux); err != nil {
		log.Fatalf("gateway: %v", err)
	}
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// 45.5 生产版（Elasticsearch geo_point）：除距离之外还要过滤、打分、聚合时用这一层。
//
//	go run .        # 连 127.0.0.1:9241（run.sh 起的单节点 ES 8.15.3）
//
// 四步：建 mapping → 灌点 → 距离查询/排序 → 三条失败路径（单位、前缀、坐标顺序）。
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

var baseURL = func() string {
	if v := os.Getenv("ES_URL"); v != "" {
		return v
	}
	return "http://127.0.0.1:9241"
}()

var httpc = &http.Client{
	Timeout: 30 * time.Second,
	Transport: &http.Transport{
		Proxy: nil, // 本机不能走系统代理，否则 127.0.0.1 会被隧道掉
	},
}

func call(method, path, body string) (int, string) {
	req, _ := http.NewRequest(method, baseURL+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpc.Do(req)
	if err != nil {
		fmt.Println("请求失败:", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func mustJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func pretty(s string) string {
	var buf bytes.Buffer
	if json.Indent(&buf, []byte(s), "", "  ") == nil {
		return buf.String()
	}
	return s
}

type poi struct {
	id  string
	lng float64
	lat float64
}

func main() {
	// ---- 0. 等 ES 就绪 ----
	for i := 0; i < 60; i++ {
		if code, _ := call("GET", "/", ""); code == 200 {
			break
		}
		time.Sleep(2 * time.Second)
	}
	_, root := call("GET", "/", "")
	var ver struct {
		Version struct {
			Number string `json:"number"`
		} `json:"version"`
	}
	json.Unmarshal([]byte(root), &ver)
	fmt.Println("Elasticsearch 版本:", ver.Version.Number)

	// 本机磁盘常年 90% 以上，ES 默认按水位线拒绝分配分片（索引会一直 red）。
	// 实验环境的固定动作，生产上不要关。
	call("PUT", "/_cluster/settings", `{"persistent":{"cluster.routing.allocation.disk.threshold_enabled":false}}`)

	idx := "poi455"
	call("DELETE", "/"+idx, "")

	fmt.Println("\n===== 1. mapping：geo_point 是专门的空间类型 =====")
	_, r := call("PUT", "/"+idx, `{
  "settings": {"number_of_shards": 1, "number_of_replicas": 0},
  "mappings": {"properties": {
    "name":  {"type": "keyword"},
    "loc":   {"type": "geo_point"},
    "gh":    {"type": "keyword"}
  }}
}`)
	fmt.Println(r)

	fmt.Println("\n===== 2. 灌 5000 个点（loc 用 [经度, 纬度] 数组）=====")
	pts := makePOIs(5000)
	var sb strings.Builder
	for _, p := range pts {
		sb.WriteString(`{"index":{"_index":"` + idx + `","_id":"` + p.id + `"}}` + "\n")
		sb.WriteString(fmt.Sprintf(`{"name":%q,"loc":[%.6f,%.6f],"gh":%q}`, p.name(), p.lng, p.lat, geohash(p.lng, p.lat, 30)) + "\n")
	}
	t0 := time.Now()
	code, r := call("POST", "/"+idx+"/_bulk?refresh=true", sb.String())
	var bulk struct {
		Errors bool `json:"errors"`
		Items  []map[string]struct {
			Status int `json:"status"`
		} `json:"items"`
	}
	json.Unmarshal([]byte(r), &bulk)
	fmt.Printf("bulk 状态 %d，errors=%v，耗时 %v\n", code, bulk.Errors, time.Since(t0).Round(time.Millisecond))
	_, cnt := call("GET", "/"+idx+"/_count", "")
	fmt.Println("条数:", strings.TrimSpace(cnt))

	fmt.Println("\n===== 3. geo_distance：3km 内、按距离升序、带距离 =====")
	_, r = call("POST", "/"+idx+"/_search", `{
  "size": 3,
  "query": {"geo_distance": {"distance": "3km", "loc": {"lat": 39.99, "lon": 116.48}}},
  "sort": [{"_geo_distance": {"loc": {"lat": 39.99, "lon": 116.48}, "order": "asc", "unit": "m"}}]
}`)
	fmt.Println(pretty(compactHits(r)))

	fmt.Println("\n===== 4. geo_bounding_box：矩形圈选（开销比圆形小，但要自己补距离）=====")
	_, r = call("POST", "/"+idx+"/_search", `{
  "size": 2,
  "query": {"geo_bounding_box": {"loc": {
    "top_left": {"lat": 40.02, "lon": 116.44},
    "bottom_right": {"lat": 39.96, "lon": 116.52}
  }}},
  "sort": [{"_geo_distance": {"loc": {"lat": 39.99, "lon": 116.48}, "order": "asc", "unit": "m"}}]
}`)
	fmt.Println(pretty(compactHits(r)))

	fmt.Println("\n===== 5. 失败路径一：distance 不带单位 → 按米算 =====")
	_, r = call("POST", "/"+idx+"/_search", `{"size":0,"query":{"geo_distance":{"distance":3,"loc":{"lat":39.99,"lon":116.48}}}}`)
	fmt.Println("写 3（想表达 3km）→", strings.TrimSpace(compactHits(r)))
	_, r = call("POST", "/"+idx+"/_search", `{"size":0,"query":{"geo_distance":{"distance":"3km","loc":{"lat":39.99,"lon":116.48}}}}`)
	fmt.Println("写 \"3km\"       →", strings.TrimSpace(compactHits(r)))

	fmt.Println("\n===== 6. 失败路径二：自己拿 geohash 前缀查，贴边就漏 =====")
	// 在格子边界两侧各放一个点，相距约 2 米
	call("PUT", "/"+idx+"/_doc/A", `{"name":"A","loc":[116.488027,39.99],"gh":"`+geohash(116.488027, 39.99, 30)+`"}`)
	call("PUT", "/"+idx+"/_doc/B?refresh=true", `{"name":"B","loc":[116.488047,39.99],"gh":"`+geohash(116.488047, 39.99, 30)+`"}`)
	fmt.Printf("A 的 30 位 geohash=%s，B 的=%s\n", geohash(116.488027, 39.99, 30), geohash(116.488047, 39.99, 30))
	_, r = call("POST", "/"+idx+"/_search", `{"size":20,"_source":["name"],"query":{"prefix":{"gh":"`+geohash(116.488027, 39.99, 30)+`"}}}`)
	fmt.Println("prefix 查 A 的前缀 → 命中 "+total(r)+" 个，其中有哪些：", pretty(compactDocs(r)))
	_, r = call("POST", "/"+idx+"/_search", `{"size":5,"query":{"geo_distance":{"distance":"10m","loc":{"lat":39.99,"lon":116.488027}}}}`)
	fmt.Println("geo_distance 10m →", pretty(compactHits(r)))

	fmt.Println("\n===== 7. 失败路径三：坐标顺序写错 =====")
	code, r = call("PUT", "/"+idx+"/_doc/bad1?refresh=true", `{"name":"bad1","loc":[39.99,116.48]}`)
	fmt.Printf("[纬度,经度] 顺序写反 → %d %s\n", code, pickError(r))
	code, r = call("PUT", "/"+idx+"/_doc/bad2?refresh=true", `{"name":"bad2","loc":"116.48,39.99"}`)
	fmt.Printf("字符串 \"116.48,39.99\"（ES 当 lat,lon 读）→ %d %s\n", code, pickError(r))

	fmt.Println("\n===== 8. 同样的坐标倒序，在外网不会报错、只会悄悄放错地方 =====")
	code, r = call("PUT", "/"+idx+"/_doc/london_ok?refresh=true", `{"name":"london_ok","loc":[-0.1276,51.5072]}`)
	fmt.Printf("伦敦 [经度-0.1276, 纬度51.5072] → %d %s\n", code, pickError(r))
	code, r = call("PUT", "/"+idx+"/_doc/london_bad?refresh=true", `{"name":"london_bad","loc":[51.5072,-0.1276]}`)
	fmt.Printf("写成 [51.5072, -0.1276]（纬度在前）→ %d %s\n", code, pickError(r))
	_, r = call("POST", "/"+idx+"/_search", `{"size":5,"_source":["name"],"query":{"geo_distance":{"distance":"1km","loc":{"lat":51.5072,"lon":-0.1276}}}}`)
	fmt.Println("查「伦敦附近 1km」→", total(r), "个，命中的是", pretty(compactDocs(r)))
	_, r = call("POST", "/"+idx+"/_search", `{"size":5,"_source":["name"],"query":{"geo_distance":{"distance":"100km","loc":{"lat":-0.1276,"lon":51.5072}}}}`)
	fmt.Println("反过来按它实际的坐标查 →", total(r), "个，命中的是", pretty(compactDocs(r)))

	fmt.Println("\n===== 9. 圆和矩形为什么不等价：角上的点 =====")
	_, r = call("POST", "/"+idx+"/_search", `{"size":0,"query":{"geo_bounding_box":{"loc":{
    "top_left":{"lat":40.02,"lon":116.44},"bottom_right":{"lat":39.96,"lon":116.52}}}}}`)
	box := total(r)
	_, r = call("POST", "/"+idx+"/_search", `{"size":0,"query":{"geo_distance":{"distance":"3.2km","loc":{"lat":39.99,"lon":116.48}}}}`)
	circ := total(r)
	fmt.Printf("同一个中心、同样边长约 6.4km：矩形 %s 个 vs 圆 %s 个 —— 差的就是四个角\n", box, circ)
}

func pickError(s string) string {
	var m map[string]interface{}
	if json.Unmarshal([]byte(s), &m) == nil {
		if e, ok := m["error"]; ok {
			b, _ := json.Marshal(e)
			t := string(b)
			if len(t) > 220 {
				t = t[:220] + "…"
			}
			return t
		}
	}
	return s
}

// compactHits 只留 _id / 距离 / 总数，便于贴进正文。
func compactHits(s string) string {
	var m struct {
		Hits struct {
			Total struct {
				Value int `json:"value"`
			} `json:"total"`
			Hits []struct {
				ID   string  `json:"_id"`
				Sort []interface{} `json:"sort"`
			} `json:"hits"`
		} `json:"hits"`
	}
	if json.Unmarshal([]byte(s), &m) != nil {
		return s
	}
	out := fmt.Sprintf(`{"total":%d,"hits":[`, m.Hits.Total.Value)
	var parts []string
	for _, h := range m.Hits.Hits {
		parts = append(parts, fmt.Sprintf(`{"id":%q,"dist":%v}`, h.ID, h.Sort))
	}
	return out + strings.Join(parts, ",") + "]}"
}

// compactDocs 打出文档正文里的 name，用来证明「它到底被存到哪了」。
func compactDocs(s string) string {
	var m struct {
		Hits struct {
			Hits []struct {
				ID     string `json:"_id"`
				Source struct {
					Name string `json:"name"`
				} `json:"_source"`
				Fields map[string]interface{} `json:"fields"`
			} `json:"hits"`
		} `json:"hits"`
	}
	if json.Unmarshal([]byte(s), &m) != nil {
		return s
	}
	var parts []string
	for _, h := range m.Hits.Hits {
		parts = append(parts, fmt.Sprintf("%s(%s)", h.ID, h.Source.Name))
	}
	return "[" + strings.Join(parts, " ") + "]"
}

func total(s string) string {
	var m struct {
		Hits struct {
			Total struct {
				Value int `json:"value"`
			} `json:"total"`
		} `json:"hits"`
	}
	if json.Unmarshal([]byte(s), &m) != nil {
		return "?"
	}
	return strconv.Itoa(m.Hits.Total.Value)
}

type poiRec struct {
	id       string
	lng, lat float64
}

func (p poiRec) name() string { return "poi-" + p.id }

func makePOIs(n int) []poiRec {
	rng := rand.New(rand.NewSource(20251211))
	out := make([]poiRec, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, poiRec{
			id:  fmt.Sprintf("%04d", i),
			lng: 116.30 + rng.Float64()*0.35,
			lat: 39.86 + rng.Float64()*0.24,
		})
	}
	return out
}

const base32 = "0123456789bcdefghjkmnpqrstuvwxyz"

// geohash 与原理版同一套实现，位数可调（这里用 30 位，格子约 900m × 610m）。
func geohash(lng, lat float64, bits int) string {
	lonMin, lonMax, latMin, latMax := -180.0, 180.0, -90.0, 90.0
	var val uint64
	for i := 0; i < bits; i++ {
		if i%2 == 0 {
			mid := (lonMin + lonMax) / 2
			val <<= 1
			if lng >= mid {
				val |= 1
				lonMin = mid
			} else {
				lonMax = mid
			}
		} else {
			mid := (latMin + latMax) / 2
			val <<= 1
			if lat >= mid {
				val |= 1
				latMin = mid
			} else {
				latMax = mid
			}
		}
	}
	var sb strings.Builder
	for s := bits - 5; s >= 0; s -= 5 {
		sb.WriteByte(base32[(val>>uint(s))&31])
	}
	return sb.String()
}


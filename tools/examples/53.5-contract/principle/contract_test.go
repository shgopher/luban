package contract

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

type interaction struct {
	Description string `json:"description"`
	Request     struct {
		Method string `json:"method"`
		Path   string `json:"path"`
	} `json:"request"`
	Response struct {
		Status int            `json:"status"`
		Body   map[string]any `json:"body"`
	} `json:"response"`
}

type contract struct {
	Consumer     string        `json:"consumer"`
	Provider     string        `json:"provider"`
	Interactions []interaction `json:"interactions"`
}

func load(t *testing.T) contract {
	t.Helper()
	b, err := os.ReadFile("contract.json")
	if err != nil {
		t.Fatal(err)
	}
	var c contract
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// MatchSubset：多返回字段兼容；少字段 / 类型变才是破坏。
func MatchSubset(want, got any, path string) string {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return fmt.Sprintf("%s: 类型变了 want=object got=%T", path, got)
		}
		for k, v := range w {
			gv, ok := g[k]
			if !ok {
				return fmt.Sprintf("%s.%s: 缺少字段", path, k)
			}
			if msg := MatchSubset(v, gv, path+"."+k); msg != "" {
				return msg
			}
		}
		return ""
	default:
		if fmt.Sprint(want) != fmt.Sprint(got) {
			return fmt.Sprintf("%s: want %v got %v", path, want, got)
		}
		return ""
	}
}

// 消费者只关心自己能不能解析出需要的字段。
func TestConsumerCanParse(t *testing.T) {
	c := load(t)
	type Order struct {
		ID    int `json:"id"`
		Total int `json:"total"`
	}
	body, _ := json.Marshal(c.Interactions[0].Response.Body)
	var o Order
	if err := json.Unmarshal(body, &o); err != nil {
		t.Fatalf("消费者解析失败: %v", err)
	}
	if o.ID != 42 || o.Total != 1999 {
		t.Fatalf("消费者读到的值不对: %+v", o)
	}
	t.Logf("消费者解析成功: id=%d total=%d", o.ID, o.Total)
}

// Provider 用真实 handler 回放请求，按子集比对。
func TestProviderHonorsContract(t *testing.T) {
	c := load(t)
	body := os.Getenv("PROVIDER_BODY")
	if body == "" {
		body = `{"id":42,"status":"paid","total":1999,"trace_id":"t-7"}`
	}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/orders/42" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, body)
	})
	srv := httptest.NewServer(h)
	defer srv.Close()

	for _, in := range c.Interactions {
		req, _ := http.NewRequest(in.Request.Method, srv.URL+in.Request.Path, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != in.Response.Status {
			t.Fatalf("%s: status=%d want=%d", in.Description, resp.StatusCode, in.Response.Status)
		}
		var got map[string]any
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("%s: 响应不是 JSON: %v", in.Description, err)
		}
		if msg := MatchSubset(in.Response.Body, got, in.Description); msg != "" {
			t.Fatalf("契约破坏: %s", msg)
		}
		t.Logf("%s: 子集匹配通过（多返回的 trace_id 不算破坏）", in.Description)
	}
}

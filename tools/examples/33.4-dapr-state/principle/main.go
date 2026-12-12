package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
)

// 业务代码只依赖这个接口（4 个方法就是全部“分布式能力”）
type Runtime interface {
	Invoke(target string, payload map[string]any) (map[string]any, error)
	GetState(key string) (string, error)
	SaveState(key, value string) error
	Publish(topic string, msg map[string]any) error
}

// 业务函数：没有 HTTP client、没有重试、没有 broker
func placeOrder(rt Runtime, orderID string, qty int) (string, error) {
	res, err := rt.Invoke("inventory", map[string]any{"op": "reserve", "qty": qty})
	if err != nil {
		return "", err
	}
	if ok, _ := res["available"].(bool); !ok {
		return "", fmt.Errorf("库存不足")
	}
	if err := rt.SaveState("order:"+orderID, "placed"); err != nil {
		return "", err
	}
	if err := rt.Publish("order.placed", map[string]any{"orderId": orderID}); err != nil {
		return "", err
	}
	return "OK", nil
}

// 实现 A：进程内（本地开发、单机、单测）
type inProcess struct{ state map[string]string }

func (r *inProcess) Invoke(target string, p map[string]any) (map[string]any, error) {
	return map[string]any{"available": true, "from": target}, nil
}
func (r *inProcess) GetState(k string) (string, error) { return r.state[k], nil }
func (r *inProcess) SaveState(k, v string) error     { r.state[k] = v; return nil }
func (r *inProcess) Publish(t string, m map[string]any) error {
	fmt.Printf("[local] publish %s %v\n", t, m)
	return nil
}

// 实现 B：HTTP sidecar（Dapr 式 API）
type sidecarRuntime struct {
	base string
	c    *http.Client
}

func (r *sidecarRuntime) Invoke(target string, p map[string]any) (map[string]any, error) {
	b, _ := json.Marshal(p)
	resp, err := r.c.Post(r.base+"/v1.0/invoke/"+target+"/method/reserve", "application/json", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *sidecarRuntime) GetState(k string) (string, error) {
	resp, err := r.c.Get(r.base + "/v1.0/state/" + k)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return string(b), nil
}

func (r *sidecarRuntime) SaveState(k, v string) error {
	resp, err := r.c.Post(r.base+"/v1.0/state/"+k, "application/json",
		bytes.NewReader([]byte(strconv.Quote(v))))
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

func (r *sidecarRuntime) Publish(t string, m map[string]any) error {
	b, _ := json.Marshal(m)
	resp, err := r.c.Post(r.base+"/v1.0/publish/"+t, "application/json", bytes.NewReader(b))
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// 一个极简的 sidecar：只负责把 API 翻译成日志
func newSidecar() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fmt.Printf("[sidecar] %s %s %s\n", r.Method, r.URL.Path, strings.TrimSpace(string(body)))
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1.0/invoke/"):
			json.NewEncoder(w).Encode(map[string]any{"available": true})
		case strings.HasPrefix(r.URL.Path, "/v1.0/state/"), strings.HasPrefix(r.URL.Path, "/v1.0/publish/"):
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
}

func main() {
	fmt.Println("=== ① runtime = 进程内实现（本地开发/单测）===")
	r1 := &inProcess{state: map[string]string{}}
	out, err := placeOrder(r1, "1001", 2)
	fmt.Printf("placeOrder -> %s %v；状态 order:1001=%s\n\n", out, err, r1.state["order:1001"])

	fmt.Println("=== ② runtime = HTTP sidecar（同一份业务代码）===")
	sc := newSidecar()
	defer sc.Close()
	r2 := &sidecarRuntime{base: sc.URL, c: &http.Client{}}
	out, err = placeOrder(r2, "1001", 2)
	fmt.Printf("placeOrder -> %s %v\n\n", out, err)

	fmt.Println("两个 runtime 下 placeOrder 的函数体完全一致：切换成本 = main 里换一行构造")
}

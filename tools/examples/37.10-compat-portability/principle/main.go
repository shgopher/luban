// 最小演示：JSON 字段演进的兼容/不兼容，以及用接口隔离存储以便移植。
// 这是教学模型，不是通用契约检测器；真实 HTTP 版本化接口在 ../production。
// 跑法：go run .   需要 Go 1.24+，无第三方依赖。
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
)

type orderV1 struct {
	ID     string `json:"id"`
	Amount int    `json:"amount"`
}

type orderV2 struct {
	ID       string `json:"id"`
	Amount   int    `json:"amount"`
	Currency string `json:"currency"`
}

func main() {
	v1JSON := []byte(`{"id":"A1","amount":100}`)
	v2JSON := []byte(`{"id":"A1","amount":100,"currency":"CNY"}`)

	fmt.Println("① 加字段：旧客户端读 v2 默认忽略未知字段 → 兼容")
	var old orderV1
	err := json.Unmarshal(v2JSON, &old)
	fmt.Printf("  old 读 v2: %+v err=%v\n", old, err)

	fmt.Println("② 加字段 + 严格模式：旧客户端 DisallowUnknownFields → 不兼容")
	dec := json.NewDecoder(bytes.NewReader(v2JSON))
	dec.DisallowUnknownFields()
	var strict orderV1
	err = dec.Decode(&strict)
	fmt.Printf("  strict old 读 v2: err=%v\n", err)

	fmt.Println("③ 新客户端读 v1：缺 currency → 反序列化不报错，但值不完整")
	var cur orderV2
	err = json.Unmarshal(v1JSON, &cur)
	fmt.Printf("  new 读 v1: %+v err=%v → 需要应用层校验 currency 非空\n", cur, err)

	fmt.Println("④ 改字段名：旧客户端读不到值，静默变 0 → 最危险")
	var oldFromRenamed orderV1
	renamedJSON := []byte(`{"id":"A1","amt":100}`)
	err = json.Unmarshal(renamedJSON, &oldFromRenamed)
	fmt.Printf("  old 读改名后的 JSON: %+v err=%v\n", oldFromRenamed, err)

	fmt.Println("⑤ 可移植性：业务代码只依赖 objectStore 接口，换存储实现不改业务")
	fmt.Println("  本地实现:", saveReport(localStore{m: map[string]string{}}))
	fmt.Println("  云端实现:", saveReport(cloudStore{m: map[string]string{}}))
}

// ---- 可移植性：接口隔离存储差异 ----
type objectStore interface {
	Put(key, val string) error
	Get(key string) (string, error)
}

type localStore struct{ m map[string]string }

func (s localStore) Put(k, v string) error { s.m["local/"+k] = v; return nil }
func (s localStore) Get(k string) (string, error) { return s.m["local/"+k], nil }

type cloudStore struct{ m map[string]string }

func (s cloudStore) Put(k, v string) error { s.m["bucket/"+k] = "enc:" + v; return nil }
func (s cloudStore) Get(k string) (string, error) { return s.m["bucket/"+k], nil }

func saveReport(s objectStore) string {
	_ = s.Put("report.txt", "ok")
	v, _ := s.Get("report.txt")
	return v
}

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
)

// 客户端按自己假设的字段名解析服务端响应
type client struct{ get func() (string, error) }

func (c client) UserName() (string, error) { return c.get() }

func main() {
	// 单元测试里的 mock：直接返回你假设的答案
	mock := client{get: func() (string, error) { return "张三", nil }}
	name, _ := mock.UserName()
	fmt.Printf("mock: UserName()=%q\n", name)

	// 真实 HTTP：服务端实际返回的字段是 name，不是 user_name
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"name":"张三"}`)
	}))
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	var body struct {
		UserName string `json:"user_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		panic(err)
	}
	fmt.Printf("real: HTTP 200, user_name=%q (want 张三)\n", body.UserName)
	fmt.Println("mock 通过，真实协议失败：这就是集成测试要抓的缺口")
}

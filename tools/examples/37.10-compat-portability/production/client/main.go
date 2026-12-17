// 严格模式客户端：拒绝未知字段。用来验证「加字段」对严格客户端是不兼容变更。
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

type orderV1 struct {
	ID     string `json:"id"`
	Amount int    `json:"amount"`
}

func main() {
	url := os.Args[1]
	resp, err := http.Get(url)
	if err != nil {
		fmt.Println("GET error:", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	dec := json.NewDecoder(resp.Body)
	dec.DisallowUnknownFields()
	var o orderV1
	err = dec.Decode(&o)
	fmt.Printf("%s status=%d strict_decode_err=%v order=%+v at=%s\n", url, resp.StatusCode, err, o, time.Now().UTC().Format(time.RFC3339))
}

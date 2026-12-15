// 生成边缘鉴权用的 HMAC-SHA256 签名；算法与密钥和 edge.js 里一致。
// 用法：go run sign.go u124
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run sign.go <uid>")
		os.Exit(2)
	}
	m := hmac.New(sha256.New, []byte("luban96-demo-key"))
	m.Write([]byte(os.Args[1]))
	fmt.Println(hex.EncodeToString(m.Sum(nil)))
}

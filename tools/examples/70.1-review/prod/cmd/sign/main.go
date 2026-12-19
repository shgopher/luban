// 生成审核回调的 HMAC 签名，供 verify.sh 构造重复 / 伪造 / 越界回调。
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) != 6 {
		fmt.Fprintln(os.Stderr, "用法: sign <audit_id> <content_id> <result> <ts> <secret>")
		os.Exit(2)
	}
	m := hmac.New(sha256.New, []byte(os.Args[5]))
	fmt.Fprintf(m, "%s|%s|%s|%s", os.Args[1], os.Args[2], os.Args[3], os.Args[4])
	fmt.Println(hex.EncodeToString(m.Sum(nil)))
}

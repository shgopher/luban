// 10.0 原理版：40 行看穿「bucket / 对象 / 预签名 URL」。
// 一个 HTTP 服务把对象存成本地文件；预签名 URL = 路径 + 过期时间 + 签名。
// 签名对不上或过期，就拒绝；对得上，就不需要账号密码。
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

var secret = []byte("my-secret") // 服务端才知道的密钥，绝不放进 URL

func sign(method, path string, exp int64) string {
	m := hmac.New(sha256.New, secret)
	fmt.Fprintf(m, "%s\n%s\n%d", method, path, exp)
	return hex.EncodeToString(m.Sum(nil))
}

func main() {
	os.MkdirAll("./objects/photo-backup", 0755)
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path // 形如 /photo-backup/note.txt：第一段是桶，剩下是对象 key
		exp, _ := strconv.ParseInt(r.URL.Query().Get("exp"), 10, 64)
		got := r.URL.Query().Get("sig")
		want := sign(r.Method, path, exp)
		if !hmac.Equal([]byte(got), []byte(want)) || exp < time.Now().Unix() {
			http.Error(w, "403 signature mismatch or expired", http.StatusForbidden)
			return
		}
		file := filepath.Join("./objects", path)
		switch r.Method {
		case "PUT":
			os.MkdirAll(filepath.Dir(file), 0755)
			os.WriteFile(file, []byte("stored: "+r.URL.Query().Get("body")), 0644)
			fmt.Fprintln(w, "PUT ok")
		case "GET":
			b, err := os.ReadFile(file)
			if err != nil { http.Error(w, "404 not found", 404); return }
			w.Write(b)
		}
	})
	exp := time.Now().Add(time.Minute).Unix()
	fmt.Printf("PUT /photo-backup/note.txt?exp=%d&sig=%s\n", exp, sign("PUT", "/photo-backup/note.txt", exp))
	fmt.Println("listening on http://127.0.0.1:19100")
	http.ListenAndServe("127.0.0.1:19100", nil)
}

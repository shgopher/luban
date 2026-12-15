package main

// 10.2 原理版：一个最小 HTTP 对象服务，把对象存成本地文件。
// 只实现五条语义：整份替换、条件写、ETag、list 分页、DELETE 幂等。
// 不依赖 MinIO，go run 就能跑；与生产版不共享代码。

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

var dir, base string

func digest(b []byte) string {
	s := md5.Sum(b)
	return hex.EncodeToString(s[:])
}

// 分片 ETag：每片先算 MD5，把 16 字节拼起来再算一次，末尾附片数。
func multipartETag(parts ...string) string {
	var raw []byte
	for _, p := range parts {
		s := md5.Sum([]byte(p))
		raw = append(raw, s[:]...)
	}
	return fmt.Sprintf("%s-%d", digest(raw), len(parts))
}

func serve(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" && r.URL.Path == "/b" { // list：字典序 + 分页
		q := r.URL.Query()
		var keys []string
		_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			name, _ := filepath.Rel(dir, path)
			if strings.HasPrefix(name, q.Get("prefix")) {
				keys = append(keys, name)
			}
			return nil
		})
		sort.Strings(keys)
		start, _ := strconv.Atoi(q.Get("start"))
		max, _ := strconv.Atoi(q.Get("max-keys"))
		end := start + max
		if end > len(keys) {
			end = len(keys)
		}
		page := keys[start:end]
		more := end < len(keys)
		next := ""
		if more {
			next = keys[end]
		}
		fmt.Fprintf(w, "keys=%v truncated=%t next=%s", page, more, next)
		return
	}

	key := strings.TrimPrefix(r.URL.Path, "/b/")
	p := filepath.Join(dir, key)
	data, _ := io.ReadAll(r.Body)
	switch r.Method {
	case "PUT":
		// If-None-Match: * = 「只有这个 key 不存在时才允许写」
		if r.Header.Get("If-None-Match") == "*" {
			if _, err := os.Stat(p); err == nil {
				w.WriteHeader(http.StatusPreconditionFailed)
				fmt.Fprint(w, "PreconditionFailed")
				return
			}
		}
		_ = os.MkdirAll(filepath.Dir(p), 0755)
		_ = os.WriteFile(p, data, 0644) // 同名 PUT = 整份替换
		w.Header().Set("ETag", `"`+digest(data)+`"`)
		fmt.Fprint(w, "PUT ok")
	case "GET":
		b, err := os.ReadFile(p)
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, "NotFound")
			return
		}
		w.Header().Set("ETag", `"`+digest(b)+`"`)
		w.Write(b)
	case "DELETE":
		_ = os.Remove(p) // 不存在也返回成功
		w.WriteHeader(http.StatusNoContent)
	}
}

func request(method, path, body, inm string) (int, string, string) {
	rq, _ := http.NewRequest(method, base+path, strings.NewReader(body))
	if inm != "" {
		rq.Header.Set("If-None-Match", inm)
	}
	resp, err := http.DefaultClient.Do(rq)
	if err != nil {
		return 0, err.Error(), ""
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header.Get("ETag")
}

func put(path, body, inm string) string {
	code, msg, et := request("PUT", path, body, inm)
	return fmt.Sprintf("HTTP=%d %s ETag=%s", code, msg, et)
}
func get(path string) string {
	code, msg, et := request("GET", path, "", "")
	return fmt.Sprintf("HTTP=%d body=%s ETag=%s", code, msg, et)
}
func del(path string) string {
	code, _, _ := request("DELETE", path, "", "")
	return fmt.Sprintf("HTTP=%d", code)
}
func list(prefix string, start, max int) string {
	code, msg, _ := request("GET", fmt.Sprintf("/b?prefix=%s&start=%d&max-keys=%d", prefix, start, max), "", "")
	return fmt.Sprintf("HTTP=%d %s", code, msg)
}

func main() {
	var err error
	dir, err = os.MkdirTemp("", "obj-sem-")
	if err != nil {
		panic(err)
	}
	s := httptest.NewServer(http.HandlerFunc(serve))
	defer s.Close()
	base = s.URL

	fmt.Println("===== 1 PUT 整份替换 =====")
	fmt.Println("PUT#1", put("/b/note.txt", "hello", ""))
	fmt.Println("GET#1", get("/b/note.txt"))
	fmt.Println("PUT#2", put("/b/note.txt", "world", ""))
	fmt.Println("GET#2", get("/b/note.txt"))

	fmt.Println("===== 2 条件写 =====")
	fmt.Println("PUT if-none-match=* 已存在", put("/b/note.txt", "other", "*"))
	fmt.Println("PUT if-none-match=* 新key", put("/b/lock", "acquired", "*"))

	fmt.Println("===== 3 ETag：整份 vs 分片 =====")
	fmt.Println("part aaa md5 =", digest([]byte("aaa")))
	fmt.Println("part bbb md5 =", digest([]byte("bbb")))
	fmt.Println("whole aaabbb md5 =", digest([]byte("aaabbb")))
	fmt.Println("multipart ETag =", multipartETag("aaa", "bbb"))

	fmt.Println("===== 4 list 分页 max-keys=2 =====")
	for _, k := range []string{"p/a1", "p/a2", "p/a3", "p/a4", "p/a5"} {
		put("/b/"+k, k, "")
	}
	fmt.Println("page1", list("p/", 0, 2))
	fmt.Println("page2", list("p/", 2, 2))
	fmt.Println("page3", list("p/", 4, 2))

	fmt.Println("===== 5 DELETE 幂等 =====")
	fmt.Println("delete#1", del("/b/lock"))
	fmt.Println("delete#2", del("/b/lock"))
	fmt.Println("GET after delete", get("/b/lock"))
}

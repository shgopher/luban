package main

import (
	"bytes"
	"fmt"
)

// Session 本意只是内部拼报文，但嵌入 bytes.Buffer 把整个方法集借了出去。
type Session struct {
	bytes.Buffer
	UserID string
}

func Audit(w interface{ Write([]byte) (int, error) }, msg string) {
	fmt.Fprintf(w, "audit: %s\n", msg)
}

func main() {
	s := &Session{UserID: "u1"}
	Audit(s, "login") // Session 意外实现了 io.Writer
	fmt.Printf("会话内部缓冲区被写入：%q\n", s.String())
}

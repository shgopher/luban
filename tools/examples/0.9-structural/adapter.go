package main

import (
	"io"
	"strings"
)

// writerFunc：把「一个函数」适配成 io.Writer —— 零分配、零结构体。
type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// countingWriter 只数字节，不做任何转换。
type countingWriter struct{ n int }

func (c *countingWriter) Write(p []byte) (int, error) { c.n += len(p); return len(p), nil }

// sliceReader：把 []string 适配成 io.Reader（源接口与目标接口不兼容）。
type sliceReader struct {
	parts []string
	buf   []byte
}

func (r *sliceReader) Read(p []byte) (int, error) {
	for len(r.buf) == 0 {
		if len(r.parts) == 0 {
			return 0, io.EOF
		}
		r.buf = append(r.buf, r.parts[0]...)
		r.parts = r.parts[1:]
	}
	n := copy(p, r.buf)
	r.buf = r.buf[n:]
	return n, nil
}

// joinAdapter 是「带转换」的适配器：每次 Write 都做一次 string 分配。
type joinAdapter struct{ w io.Writer }

func (a joinAdapter) Write(p []byte) (int, error) {
	return a.w.Write([]byte(strings.ToUpper(string(p))))
}

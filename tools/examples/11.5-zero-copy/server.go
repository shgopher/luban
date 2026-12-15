package main

import (
	"compress/gzip"
	"flag"
	"io"
	"log"
	"net/http"
	"os"
)

// noReaderFrom 包住 ResponseWriter，但不暴露 io.ReaderFrom。
// net/http 于是走普通的 io.Copy 缓冲拷贝，sendfile 被强制关掉。
type noReaderFrom struct{ http.ResponseWriter }

func (w noReaderFrom) Write(p []byte) (int, error) { return w.ResponseWriter.Write(p) }

func main() {
	mode := flag.String("mode", "plain", "plain | gzip | nowrap")
	file := flag.String("file", "payload.bin", "要发送的文件")
	addr := flag.String("addr", "127.0.0.1:18080", "监听地址")
	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	})
	mux.HandleFunc("/file", func(w http.ResponseWriter, r *http.Request) {
		switch *mode {
		case "plain":
			http.ServeFile(w, r, *file) // 原样发送，内核可用 sendfile
		case "nowrap":
			http.ServeFile(noReaderFrom{w}, r, *file) // 同一份文件，强制退回 read+write
		case "gzip":
			data, err := os.ReadFile(*file) // 数据必须先进用户态
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Encoding", "gzip")
			gz := gzip.NewWriter(w)
			_, _ = gz.Write(data)
			_ = gz.Close()
		default:
			http.Error(w, "unknown mode", 400)
		}
	})

	log.Printf("mode=%s file=%s addr=%s", *mode, *file, *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

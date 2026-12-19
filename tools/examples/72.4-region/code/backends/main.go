package main

// 三个"区域入口"后端：每个进程只占一个端口，方便演示"拔掉一个区"会怎样。
// 用法：go run . 28081 cn-north
import (
	"fmt"
	"net/http"
	"os"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Println("用法：go run . <端口> <区域名>")
		os.Exit(2)
	}
	port, name := os.Args[1], os.Args[2]
	http.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "backend=%s\n", name)
	})
	fmt.Printf("listening 127.0.0.1:%s as %s\n", port, name)
	if err := http.ListenAndServe("127.0.0.1:"+port, nil); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
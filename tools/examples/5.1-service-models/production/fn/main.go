// FaaS 视角的函数：一次调用一个进程，只认事件与传入的状态文件视图。
package main

import (
	"fmt"
	"os"
	"time"
)

func main() {
	event := os.Getenv("EVENT")
	if event == "" {
		event = "none"
	}
	if event == "slow" {
		time.Sleep(3 * time.Second)
	}
	seen := "no"
	if _, err := os.Stat("/tmp/luban51-marker"); err == nil {
		seen = "yes"
	}
	_ = os.WriteFile("/tmp/luban51-marker", []byte(event), 0644)
	fmt.Printf("event=%s state_seen=%s wrote_marker=yes\n", event, seen)
}

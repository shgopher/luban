package main

import (
	"fmt"
	"net/http"
	"strconv"
	"time"
)

func main() {
	client := &http.Client{}
	for i := 1; i <= 12; i++ {
		resp, err := client.Get("http://127.0.0.1:18080/")
		if err != nil {
			fmt.Println("请求失败：", err)
			return
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			wait, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
			fmt.Printf("第 %2d 个请求：429，按 Retry-After 等 %ds\n", i, wait)
			resp.Body.Close()
			time.Sleep(time.Duration(wait) * time.Second)
			resp, err = client.Get("http://127.0.0.1:18080/")
			if err != nil {
				fmt.Println("重试失败：", err)
				return
			}
			fmt.Printf("        重试结果：%d\n", resp.StatusCode)
		} else {
			fmt.Printf("第 %2d 个请求：%d\n", i, resp.StatusCode)
		}
		resp.Body.Close()
	}
}

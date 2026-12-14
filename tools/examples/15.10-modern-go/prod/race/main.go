// Command race 故意制造一次真实数据竞争，供 go run -race 抓现行。
// 只在示例区运行；生产代码不要这样写。
package main

import "fmt"

func main() {
	n := 0
	done := make(chan struct{})
	for i := 0; i < 2; i++ {
		go func() {
			n++ // 两个 goroutine 同时写，无同步
			done <- struct{}{}
		}()
	}
	<-done
	<-done
	fmt.Println("n =", n)
}

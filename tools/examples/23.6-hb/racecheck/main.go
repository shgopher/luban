package main

import "fmt"

func main() {
	// 反面：读与写之间没有 happens-before 边
	x := 0
	go func() { x = 42 }()
	fmt.Println("读到 x:", x)

	// 正面：close(done) 与 <-done 建立同步边，读到 y 有保证
	y := 0
	done := make(chan struct{})
	go func() {
		y = 42
		close(done)
	}()
	<-done
	fmt.Println("读到 y:", y)
}

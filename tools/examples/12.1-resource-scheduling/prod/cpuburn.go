package main

import (
	"fmt"
	"time"
)

func main() {
	end := time.Now().Add(8 * time.Second)
	n := 0
	for time.Now().Before(end) {
		n++
		if n%20000000 == 0 {
			fmt.Println("burn tick", n)
		}
	}
	fmt.Println("done", n)
}

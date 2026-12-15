package main

import (
	"fmt"
	"time"
)

func main() {
	blocks := make([][]byte, 0, 64)
	for i := 1; i <= 64; i++ {
		b := make([]byte, 16<<20)
		for j := range b {
			b[j] = byte(i)
		}
		blocks = append(blocks, b)
		fmt.Printf("alloc chunk=%d size=16MiB total=%dMiB\n", i, i*16)
		time.Sleep(100 * time.Millisecond)
	}
	fmt.Println("unexpected: survived the 64MiB limit", len(blocks))
}

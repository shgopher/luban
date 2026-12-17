package main

import "fmt"

func main() {
	for _, total := range []int{2000, 1999} {
		fmt.Printf("total=%d original=%d mutant=%d\n", total, total*90/100, total/100*90)
	}
}

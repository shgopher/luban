package main

import "fmt"

func pick(langs, services int) string {
	if langs >= 3 || services >= 20 {
		return "Sidecar"
	}
	return "SDK"
}

func main() {
	fmt.Println(pick(1, 6))
	fmt.Println(pick(3, 12))
}
